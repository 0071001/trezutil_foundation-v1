package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/payouts"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// PayoutHandler serves what Trezutil owes: the administration's view and a business's own statement. Rights are
// checked by the service.
type PayoutHandler struct{ svc *payouts.Service }

// NewPayoutHandler creates the handler.
func NewPayoutHandler(svc *payouts.Service) *PayoutHandler { return &PayoutHandler{svc: svc} }

// Register adds the routes.
func (h *PayoutHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/payouts", h.all)
	mux.HandleFunc("POST /api/v1/admin/payouts", h.record)
	mux.HandleFunc("PUT /api/v1/admin/payouts/commission", h.setCommission)
	mux.HandleFunc("GET /api/v1/sellers/payouts", h.mine)
}

func (h *PayoutHandler) fail(w http.ResponseWriter, err error) {
	reply := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	switch {
	case errors.Is(err, domain.ErrInsufficientPermissions):
		reply(http.StatusForbidden, "FORBIDDEN", "Insufficient permissions")
	case errors.Is(err, domain.ErrPayoutExceedsOwed):
		reply(http.StatusConflict, "PAYOUT_EXCEEDS_OWED", err.Error())
	case errors.Is(err, domain.ErrInvalidPayout):
		reply(http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	default:
		writeFailure(w, "PAYOUT_FAILED", err)
	}
}

func balancesJSON(list []payouts.Balance) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(list))
	for _, b := range list {
		out = append(out, map[string]interface{}{"payee_type": b.PayeeType, "payee_id": b.PayeeID, "name": b.Name, "phone": b.Phone, "currency": b.Currency,
			"earned_minor": b.EarnedMinor, "pending_minor": b.PendingMinor, "paid_minor": b.PaidMinor, "owed_minor": b.OwedMinor, "orders": b.Orders})
	}
	return out
}

func payoutsJSON(list []domain.Payout) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(list))
	for _, p := range list {
		out = append(out, map[string]interface{}{"id": p.ID, "payee_type": p.PayeeType, "payee_id": p.PayeeID, "amount_minor": p.AmountMinor,
			"currency": p.Currency, "method": p.Method, "reference": p.Reference, "note": p.Note, "created_at": p.CreatedAt.Format(time.RFC3339)})
	}
	return out
}

func (h *PayoutHandler) all(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	balances, err := h.svc.All(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	history, err := h.svc.History(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	bps, err := h.svc.Commission(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(history) > 100 {
		history = history[:100]
	}
	writeJSON(w, map[string]interface{}{"balances": balancesJSON(balances), "payouts": payoutsJSON(history), "commission_bps": bps}, http.StatusOK)
}

func (h *PayoutHandler) record(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		PayeeType   string `json:"payee_type"`
		PayeeID     string `json:"payee_id"`
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
		Method      string `json:"method"`
		Reference   string `json:"reference"`
		Note        string `json:"note"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	err := h.svc.Record(r.Context(), userID, domain.Payout{PayeeType: req.PayeeType, PayeeID: req.PayeeID, AmountMinor: req.AmountMinor,
		Currency: req.Currency, Method: req.Method, Reference: req.Reference, Note: req.Note, RequestKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PayoutHandler) setCommission(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		BPS *int `json:"bps"`
	}
	if err := readJSONBody(r, &req); err != nil || req.BPS == nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "bps is required"}}, http.StatusBadRequest)
		return
	}
	if err := h.svc.SetCommission(r.Context(), userID, *req.BPS); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PayoutHandler) mine(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	st, err := h.svc.Mine(r.Context(), userID, r.URL.Query().Get("organization_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{"balances": balancesJSON(st.Balances), "payouts": payoutsJSON(st.Payouts), "commission_bps": st.BPS}, http.StatusOK)
}
