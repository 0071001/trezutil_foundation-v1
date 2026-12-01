package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/identity"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
	"github.com/trezutil/trezutil/packages/common"
)

// PhoneUseCases is implemented by identity.Service.
type PhoneUseCases interface {
	OTPDelivery(ctx context.Context, challengeID string) (domain.OTPDelivery, error)
	RequestPhoneLink(ctx context.Context, userID, phone string) (string, int64, error)
	VerifyPhoneLink(ctx context.Context, userID, challengeID, code string) (*domain.User, error)
}

// PhoneHandler serves what concerns the phone number besides signing in:
//
//	POST /api/v1/auth/otp-status        {"request_id"} → {"status": "accepted|sent|delivered|read|failed|unknown", "error_code"?}
//	POST /api/v1/auth/phone/request-otp {"phone"} → like request-otp; signed in: the code adds the number to the account
//	POST /api/v1/auth/phone/verify      {"request_id","code"} → the account with its number
type PhoneHandler struct {
	useCases PhoneUseCases
	requests *common.WindowLimiter
	statuses *common.WindowLimiter
}

// NewPhoneHandler builds the handler; perIPPer10Min bounds the codes one address may ask for.
func NewPhoneHandler(useCases PhoneUseCases, perIPPer10Min int) *PhoneHandler {
	if perIPPer10Min <= 0 {
		perIPPer10Min = 20
	}
	return &PhoneHandler{
		useCases: useCases,
		requests: common.NewWindowLimiter(perIPPer10Min, 10*time.Minute),
		// The sign-in screen asks a few times for each code it requested.
		statuses: common.NewWindowLimiter(perIPPer10Min*12, 10*time.Minute),
	}
}

// Register mounts the routes.
func (h *PhoneHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/otp-status", h.status)
	mux.HandleFunc("POST /api/v1/auth/phone/request-otp", h.requestLink)
	mux.HandleFunc("POST /api/v1/auth/phone/verify", h.verifyLink)
}

func (h *PhoneHandler) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.statuses.Allow(common.ClientIP(r)) {
		writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: "Too many requests; try again later"}}, http.StatusTooManyRequests)
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
	}
	if err := readJSONBody(r, &req); err != nil || req.RequestID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "request_id is required"}}, http.StatusBadRequest)
		return
	}
	d, err := h.useCases.OTPDelivery(r.Context(), req.RequestID)
	if err != nil {
		writeFailure(w, "STATUS_FAILED", err)
		return
	}
	out := map[string]string{"status": d.Status}
	if d.ErrorCode != "" {
		out["error_code"] = d.ErrorCode
	}
	writeJSON(w, out, http.StatusOK)
}

func (h *PhoneHandler) requestLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if !h.requests.Allow(common.ClientIP(r)) {
		writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: "Too many requests; try again later"}}, http.StatusTooManyRequests)
		return
	}
	var req struct {
		Phone string `json:"phone"`
	}
	if err := readJSONBody(r, &req); err != nil || req.Phone == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "phone is required"}}, http.StatusBadRequest)
		return
	}
	id, expiresAt, err := h.useCases.RequestPhoneLink(r.Context(), userID, req.Phone)
	if err != nil {
		h.fail(w, err, true)
		return
	}
	phone, _ := domain.ParsePhone(req.Phone)
	writeJSON(w, map[string]interface{}{"request_id": id, "expires_at": isoTime(expiresAt), "phone": phone}, http.StatusOK)
}

func (h *PhoneHandler) verifyLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
		Code      string `json:"code"`
	}
	if err := readJSONBody(r, &req); err != nil || req.RequestID == "" || req.Code == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "request_id and code are required"}}, http.StatusBadRequest)
		return
	}
	user, err := h.useCases.VerifyPhoneLink(r.Context(), userID, req.RequestID, req.Code)
	if err != nil {
		h.fail(w, err, false)
		return
	}
	writeJSON(w, toUserJSON(user), http.StatusOK)
}

// fail answers a refused request. A wrong code is a 400 here, never a 401: the session itself is fine.
func (h *PhoneHandler) fail(w http.ResponseWriter, err error, sending bool) {
	refuse := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	switch {
	case errors.Is(err, domain.ErrInvalidPhone):
		refuse(http.StatusBadRequest, "INVALID_PHONE", "Enter a valid phone number")
	case errors.Is(err, domain.ErrInvalidOTP):
		refuse(http.StatusBadRequest, "INVALID_CODE", "The code is invalid or has expired")
	case errors.Is(err, domain.ErrOTPRateLimited):
		refuse(http.StatusTooManyRequests, "RATE_LIMITED", err.Error())
	case errors.Is(err, identity.ErrPhoneTaken):
		refuse(http.StatusConflict, "PHONE_TAKEN", "This number already belongs to another account")
	case errors.Is(err, identity.ErrPhoneAlreadySet):
		refuse(http.StatusConflict, "PHONE_ALREADY_SET", "This account already has a phone number")
	case errors.Is(err, identity.ErrStaffPhone):
		refuse(http.StatusForbidden, "STAFF_PHONE", "A staff account's phone number is added by the platform team")
	case errors.Is(err, domain.ErrUserSuspended):
		refuse(http.StatusForbidden, "ACCOUNT_SUSPENDED", "This account is suspended")
	case errors.Is(err, domain.ErrUserNotFound):
		auth.WriteUnauthorized(w, "USER_NOT_FOUND", "Account not found")
	case sending:
		refuse(http.StatusServiceUnavailable, "OTP_DELIVERY_FAILED", "Could not send a verification code right now")
	default:
		writeFailure(w, "PHONE_LINK_FAILED", err)
	}
}
