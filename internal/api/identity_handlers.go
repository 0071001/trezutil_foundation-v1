package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/botguard"
	"github.com/trezutil/trezutil/internal/application/identity"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
	"github.com/trezutil/trezutil/packages/common"
	"github.com/trezutil/trezutil/packages/observability"
)

// IdentityUseCases is implemented by identity.Service.
type IdentityUseCases interface {
	RequestOTP(ctx context.Context, phone string) (string, int64, error)
	VerifyOTP(ctx context.Context, challengeID, code string) (*identity.Session, error)
	Refresh(ctx context.Context, refreshToken string) (*identity.Session, error)
	Me(ctx context.Context, userID string) (*domain.User, error)
}

// StaffAuthenticator is implemented by identity.Service when staff sign-in with
// email and password is enabled.
type StaffAuthenticator interface {
	StaffLogin(ctx context.Context, email, password string) (*identity.Session, error)
}

// IdentityHandler serves /api/v1/auth/*.
type IdentityHandler struct {
	useCases     IdentityUseCases
	ipLimiter    *common.WindowLimiter
	staffLimiter *common.WindowLimiter
	guard        *botguard.Guard
}

// WithBotGuard asks for a challenge on code requests once an address goes past its free allowance.
func (h *IdentityHandler) WithBotGuard(g *botguard.Guard) *IdentityHandler {
	h.guard = g
	return h
}

// NewIdentityHandler creates an IdentityHandler. OTP requests are limited per
// client IP in addition to the per-phone limit enforced by the service.
func NewIdentityHandler(useCases IdentityUseCases) *IdentityHandler {
	return NewIdentityHandlerWithLimit(useCases, 20)
}

// NewIdentityHandlerWithLimit sets the per-IP OTP request limit per 10 minutes.
func NewIdentityHandlerWithLimit(useCases IdentityUseCases, perIPPer10Min int) *IdentityHandler {
	if perIPPer10Min <= 0 {
		perIPPer10Min = 20
	}
	return &IdentityHandler{
		useCases:     useCases,
		ipLimiter:    common.NewWindowLimiter(perIPPer10Min, 10*time.Minute),
		staffLimiter: common.NewWindowLimiter(10, 10*time.Minute),
	}
}

// WithStaffLoginLimit sets how many staff sign-in attempts one client IP may
// make per 10 minutes (default 10), on top of the per-account lockout.
func (h *IdentityHandler) WithStaffLoginLimit(perIPPer10Min int) *IdentityHandler {
	if perIPPer10Min > 0 {
		h.staffLimiter = common.NewWindowLimiter(perIPPer10Min, 10*time.Minute)
	}
	return h
}

type userJSON struct {
	ID          string   `json:"id"`
	Phone       string   `json:"phone"`
	Email       *string  `json:"email,omitempty"`
	DisplayName string   `json:"display_name"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	VerifiedAt  *string  `json:"verified_at,omitempty"`
}

func toUserJSON(u *domain.User) userJSON {
	roles := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		roles = append(roles, string(r))
	}
	out := userJSON{
		ID:          u.ID,
		Phone:       u.Phone,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Status:      string(u.Status),
		Roles:       roles,
		CreatedAt:   isoTime(u.CreatedAt),
		UpdatedAt:   isoTime(u.UpdatedAt),
	}
	if u.VerifiedAt != nil {
		v := isoTime(*u.VerifiedAt)
		out.VerifiedAt = &v
	}
	return out
}

func sessionJSON(s *identity.Session) map[string]interface{} {
	return map[string]interface{}{
		"user": toUserJSON(s.User),
		"tokens": map[string]string{
			"access_token":  s.AccessToken,
			"refresh_token": s.RefreshToken,
			"expires_at":    isoTime(s.ExpiresAt),
		},
	}
}

// RequestOTPH handles POST /api/v1/auth/request-otp
func (h *IdentityHandler) RequestOTPH(w http.ResponseWriter, r *http.Request) {
	if !h.ipLimiter.Allow(common.ClientIP(r)) {
		writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: "Too many requests; try again later"}}, http.StatusTooManyRequests)
		return
	}
	var req struct {
		Phone          string `json:"phone"`
		Website        string `json:"website"` // honeypot: hidden from people, filled by scripts
		ChallengeToken string `json:"challenge_token"`
	}
	if err := readJSONBody(r, &req); err != nil || req.Phone == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "phone is required"}}, http.StatusBadRequest)
		return
	}
	if req.Website != "" {
		// A script filled the hidden field. It is answered like a success so it learns nothing, and nothing is sent.
		observability.SecurityEvents.Inc("honeypot")
		logger := common.Logger("identity-service")
		logger.Warn().Str("event", "security.honeypot").Str("remote", common.ClientIP(r)).Msg("security: honeypot field filled on a code request")
		writeJSON(w, map[string]interface{}{"request_id": domain.NewID(), "expires_at": isoTime(time.Now().Add(5 * time.Minute).Unix())}, http.StatusOK)
		return
	}
	switch err := h.guard.Check(r.Context(), common.ClientIP(r), req.ChallengeToken); {
	case errors.Is(err, botguard.ErrChallengeRequired):
		writeJSON(w, map[string]interface{}{"error": Error{Code: "CHALLENGE_REQUIRED", Message: "Please confirm you are human"}, "challenge": map[string]string{"provider": "turnstile", "site_key": h.guard.SiteKey()}}, http.StatusPreconditionRequired)
		return
	case errors.Is(err, botguard.ErrChallengeFailed):
		observability.SecurityEvents.Inc("challenge_failed")
		writeJSON(w, ErrorResponse{Error: Error{Code: "CHALLENGE_FAILED", Message: "The check was not passed; try again"}}, http.StatusForbidden)
		return
	}
	id, expiresAt, err := h.useCases.RequestOTP(r.Context(), req.Phone)
	switch {
	case err == nil:
		// The number as it was understood, so the person can check where the code went.
		phone, _ := domain.ParsePhone(req.Phone)
		writeJSON(w, map[string]interface{}{"request_id": id, "expires_at": isoTime(expiresAt), "phone": phone}, http.StatusOK)
	case errors.Is(err, domain.ErrInvalidPhone):
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_PHONE", Message: "Enter a valid phone number"}}, http.StatusBadRequest)
	case errors.Is(err, domain.ErrOTPRateLimited):
		writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: err.Error()}}, http.StatusTooManyRequests)
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "OTP_DELIVERY_FAILED", Message: "Could not send a verification code right now"}}, http.StatusServiceUnavailable)
	}
}

// VerifyOTPH handles POST /api/v1/auth/verify-otp
func (h *IdentityHandler) VerifyOTPH(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequestID string `json:"request_id"`
		Code      string `json:"code"`
	}
	if err := readJSONBody(r, &req); err != nil || req.RequestID == "" || req.Code == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "request_id and code are required"}}, http.StatusBadRequest)
		return
	}
	session, err := h.useCases.VerifyOTP(r.Context(), req.RequestID, req.Code)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	writeJSON(w, sessionJSON(session), http.StatusOK)
}

// StaffLoginH handles POST /api/v1/auth/staff/login: platform staff (admin,
// operator, moderator) sign in with an email address and a password. Every
// failure answers the same 401, so the response never says which part was wrong.
func (h *IdentityHandler) StaffLoginH(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	staff, ok := h.useCases.(StaffAuthenticator)
	if !ok {
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_FOUND", Message: "Staff sign-in is not available"}}, http.StatusNotFound)
		return
	}
	if !h.staffLimiter.Allow(common.ClientIP(r)) {
		writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: "Too many sign-in attempts; try again later"}}, http.StatusTooManyRequests)
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSONBody(r, &req); err != nil || req.Email == "" || req.Password == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "email and password are required"}}, http.StatusBadRequest)
		return
	}
	session, err := staff.StaffLogin(r.Context(), req.Email, req.Password)
	switch {
	case err == nil:
		writeJSON(w, sessionJSON(session), http.StatusOK)
	case errors.Is(err, domain.ErrInvalidCredentials):
		observability.SecurityEvents.Inc("staff_login_failed")
		auth.WriteUnauthorized(w, "INVALID_CREDENTIALS", "Email or password is incorrect")
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "AUTH_FAILED", Message: "Sign-in failed"}}, http.StatusInternalServerError)
	}
}

// RefreshH handles POST /api/v1/auth/refresh
func (h *IdentityHandler) RefreshH(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := readJSONBody(r, &req); err != nil || req.RefreshToken == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "refresh_token is required"}}, http.StatusBadRequest)
		return
	}
	session, err := h.useCases.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	writeJSON(w, sessionJSON(session), http.StatusOK)
}

// SessionEnder is implemented by identity.Service.
type SessionEnder interface {
	Logout(ctx context.Context, refreshToken string) error
	LogoutAll(ctx context.Context, userID string) error
}

// LogoutH handles POST /api/v1/auth/logout {"refresh_token"}: ends that sign-in on the server. The answer is the same
// whether or not the token was known, so it reveals nothing.
func (h *IdentityHandler) LogoutH(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := readJSONBody(r, &req); err != nil || req.RefreshToken == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "refresh_token is required"}}, http.StatusBadRequest)
		return
	}
	if e, ok := h.useCases.(SessionEnder); ok {
		if err := e.Logout(r.Context(), req.RefreshToken); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "LOGOUT_FAILED", Message: "Sign-out failed, try again"}}, http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// LogoutAllH handles POST /api/v1/auth/logout-all: ends every sign-in of the caller, on every device.
func (h *IdentityHandler) LogoutAllH(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if e, ok := h.useCases.(SessionEnder); ok {
		if err := e.LogoutAll(r.Context(), userID); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "LOGOUT_FAILED", Message: "Sign-out failed, try again"}}, http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// MeH handles GET /api/v1/auth/users/me
func (h *IdentityHandler) MeH(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	user, err := h.useCases.Me(r.Context(), userID)
	if err != nil {
		auth.WriteUnauthorized(w, "USER_NOT_FOUND", "Account not found")
		return
	}
	writeJSON(w, toUserJSON(user), http.StatusOK)
}

// ProfileEditor is implemented by identity.Service.
type ProfileEditor interface {
	UpdateProfile(ctx context.Context, userID string, in identity.ProfileUpdate) (*domain.User, error)
}

// UpdateMeH handles PATCH /api/v1/auth/users/me {"display_name"?, "email"?}.
func (h *IdentityHandler) UpdateMeH(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	editor, ok := h.useCases.(ProfileEditor)
	if !ok {
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_AVAILABLE", Message: "Profile editing is not available"}}, http.StatusServiceUnavailable)
		return
	}
	var body struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
	}
	if err := readJSONBody(r, &body); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	user, err := editor.UpdateProfile(r.Context(), userID, identity.ProfileUpdate{DisplayName: body.DisplayName, Email: body.Email})
	switch {
	case err == nil:
		writeJSON(w, toUserJSON(user), http.StatusOK)
	case errors.Is(err, identity.ErrInvalidProfile):
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_PROFILE", Message: err.Error()}}, http.StatusBadRequest)
	case errors.Is(err, identity.ErrStaffEmail):
		writeJSON(w, ErrorResponse{Error: Error{Code: "STAFF_EMAIL", Message: err.Error()}}, http.StatusForbidden)
	case errors.Is(err, identity.ErrEmailTaken):
		writeJSON(w, ErrorResponse{Error: Error{Code: "EMAIL_TAKEN", Message: err.Error()}}, http.StatusConflict)
	case errors.Is(err, domain.ErrUserSuspended):
		writeJSON(w, ErrorResponse{Error: Error{Code: "ACCOUNT_SUSPENDED", Message: "This account is suspended"}}, http.StatusForbidden)
	default:
		writeFailure(w, "PROFILE_UPDATE_FAILED", err)
	}
}

func (h *IdentityHandler) writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUserSuspended):
		writeJSON(w, ErrorResponse{Error: Error{Code: "ACCOUNT_SUSPENDED", Message: "This account is suspended"}}, http.StatusForbidden)
	case errors.Is(err, domain.ErrInvalidOTP), errors.Is(err, domain.ErrUserNotFound):
		auth.WriteUnauthorized(w, "INVALID_CREDENTIALS", "The code is invalid or has expired")
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "AUTH_FAILED", Message: "Sign-in failed"}}, http.StatusInternalServerError)
	}
}

// isoTime formats a Unix timestamp as RFC 3339 (UTC) for the auth API.
func isoTime(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}
