package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/trezutil/trezutil/internal/application/payment"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
	"github.com/trezutil/trezutil/packages/observability"
)

// PaymentUseCases defines the interface for payment operations in the API layer.
type PaymentUseCases interface {
	CreatePayment(ctx context.Context, orgID, actorID, orderID string, amount domain.Money,
		methodType domain.PaymentMethodType, methodID, idempotencyKey string,
		metadata map[string]interface{}) (*domain.Payment, error)
	CancelPayment(ctx context.Context, orgID, actorID, paymentID, idempotencyKey string) (*domain.Payment, error)
	CapturePayment(ctx context.Context, orgID, actorID, paymentID, idempotencyKey string,
		amount *domain.Money) (*domain.Payment, error)
	RefundPayment(ctx context.Context, orgID, actorID, paymentID, idempotencyKey string,
		amount *domain.Money) (*domain.Payment, *domain.Refund, error)
	GetPayment(ctx context.Context, orgID, paymentID string) (*domain.Payment, error)
	GetPaymentStatus(ctx context.Context, orgID, actorID, paymentID, idempotencyKey string) (*domain.Payment, error)
	ListRefunds(ctx context.Context, orgID, paymentID string, offset, limit int) ([]*domain.Refund, error)
	AuthorizePayment(ctx context.Context, orgID, actorID, paymentID, idempotencyKey string) (*domain.Payment, error)
}

// PaymentWebhookProcessor defines the interface for processing payment webhooks.
type PaymentWebhookProcessor interface {
	ProcessWebhook(ctx context.Context, orgID, providerCode string, signature string, body []byte) error
}

// PaymentAccess authorizes payment operations for the authenticated actor.
type PaymentAccess interface {
	CanCreate(ctx context.Context, actorID, orgID, orderID string) error
	CanView(ctx context.Context, actorID, orgID, paymentID string) error
	CanManage(ctx context.Context, actorID, orgID, paymentID string) error
}

// PaymentHandler handles payment HTTP requests.
type PaymentHandler struct {
	paymentUseCases PaymentUseCases
	webhookHandler  PaymentWebhookProcessor
	access          PaymentAccess
}

// WithAccessPolicy sets the authorization policy applied to every
// non-webhook endpoint. Production wiring must always set it.
func (h *PaymentHandler) WithAccessPolicy(access PaymentAccess) *PaymentHandler {
	h.access = access
	return h
}

// authorize runs check (when a policy is configured) and writes 403/404 on refusal.
func (h *PaymentHandler) authorize(w http.ResponseWriter, check func(PaymentAccess) error) bool {
	if h.access == nil {
		// Fail closed: a handler built without a policy must not let anyone through.
		writeJSON(w, ErrorResponse{Error: Error{Code: "FORBIDDEN", Message: "Insufficient permissions"}}, http.StatusForbidden)
		return false
	}
	err := check(h.access)
	switch {
	case err == nil:
		return true
	case errors.Is(err, domain.ErrInsufficientPermissions):
		writeJSON(w, ErrorResponse{Error: Error{Code: "FORBIDDEN", Message: "Insufficient permissions"}}, http.StatusForbidden)
	case errors.Is(err, domain.ErrOrderNotFound):
		writeJSON(w, ErrorResponse{Error: Error{Code: "ORDER_NOT_FOUND", Message: "Order not found"}}, http.StatusNotFound)
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "PAYMENT_NOT_FOUND", Message: "Payment not found"}}, http.StatusNotFound)
	}
	return false
}

// NewPaymentHandler creates a new PaymentHandler.
func NewPaymentHandler(useCases PaymentUseCases, webhook PaymentWebhookProcessor) *PaymentHandler {
	return &PaymentHandler{
		paymentUseCases: useCases,
		webhookHandler:  webhook,
	}
}

func (h *PaymentHandler) paymentIDFromPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	pid := r.PathValue("payment_id")
	if pid == "" {
		pid = r.URL.Query().Get("payment_id")
	}
	if pid == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_PAYMENT_ID", Message: "payment_id required"}}, http.StatusBadRequest)
		return "", false
	}
	return pid, true
}

func (h *PaymentHandler) orgIDFromQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	orgID := r.URL.Query().Get("organization_id")
	if orgID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_ORG_ID", Message: "organization_id required"}}, http.StatusBadRequest)
		return "", false
	}
	return orgID, true
}

// actorID returns the authenticated user; client-supplied user IDs are ignored.
func (h *PaymentHandler) actorID(w http.ResponseWriter, r *http.Request) (string, bool) {
	return auth.RequireUser(w, r)
}

// CreatePaymentH handles POST /api/v1/payments
func (h *PaymentHandler) CreatePaymentH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}

	var req struct {
		OrderID         string                 `json:"order_id"`
		AmountMinor     int64                  `json:"amount_minor"`
		Currency        string                 `json:"currency"`
		PaymentMethod   string                 `json:"payment_method_type"`
		PaymentMethodID string                 `json:"payment_method_id"`
		IdempotencyKey  string                 `json:"idempotency_key"`
		Metadata        map[string]interface{} `json:"metadata"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	if req.OrderID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_ORDER_ID", Message: "order_id required"}}, http.StatusBadRequest)
		return
	}
	if req.AmountMinor <= 0 {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_AMOUNT", Message: "amount_minor must be positive"}}, http.StatusBadRequest)
		return
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	if req.PaymentMethodID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_PAYMENT_METHOD", Message: "payment_method_id required"}}, http.StatusBadRequest)
		return
	}

	methodType := domain.PaymentMethodType(req.PaymentMethod)
	if !methodType.IsValid() {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_PAYMENT_METHOD", Message: "invalid payment_method_type"}}, http.StatusBadRequest)
		return
	}

	idempotencyKey := req.IdempotencyKey
	if idempotencyKey == "" {
		idempotencyKey = r.Header.Get("Idempotency-Key")
	}

	// Keys that drive server-side settlement (credit purchases) are never
	// accepted from clients.
	for _, reserved := range []string{"credit_pack", "plan_id", "owner_type", "owner_id", "organization_id", "order_id"} {
		delete(req.Metadata, reserved)
	}

	if !h.authorize(w, func(a PaymentAccess) error { return a.CanCreate(r.Context(), actorID, orgID, req.OrderID) }) {
		return
	}

	p, err := h.paymentUseCases.CreatePayment(r.Context(), orgID, actorID, req.OrderID,
		domain.Money{AmountMinor: req.AmountMinor, Currency: req.Currency},
		methodType, req.PaymentMethodID, idempotencyKey, req.Metadata)
	if err != nil {
		if isConflictError(err) {
			writeJSON(w, ErrorResponse{Error: Error{Code: "IDEMPOTENCY_CONFLICT", Message: err.Error()}}, http.StatusConflict)
			return
		}
		if errors.Is(err, domain.ErrOrderNotPayable) {
			writeJSON(w, ErrorResponse{Error: Error{Code: "ORDER_NOT_PAYABLE", Message: err.Error()}}, http.StatusConflict)
			return
		}
		if errors.Is(err, domain.ErrNoProvidersAvailable) || errors.Is(err, domain.ErrProviderNotUsable) {
			writeJSON(w, ErrorResponse{Error: Error{Code: "PAYMENT_PROVIDER_UNAVAILABLE", Message: "No payment provider is currently available"}}, http.StatusServiceUnavailable)
			return
		}
		writeFailure(w, "PAYMENT_CREATE_FAILED", err)
		return
	}

	resp := map[string]interface{}{
		"payment_id":          p.ID,
		"status":              string(p.Status),
		"amount":              p.Amount.AmountMinor,
		"currency":            p.Amount.Currency,
		"provider_id":         p.ProviderID,
		"provider_payment_id": p.ProviderPaymentID,
	}
	if len(p.ClientAction) > 0 {
		// Payer-facing completion data (e.g. Stripe client_secret +
		// publishable key for Stripe.js). Only the authorized payer or
		// organization staff reach this point.
		resp["client_action"] = p.ClientAction
	}
	writeJSON(w, resp, http.StatusCreated)
}

// GetPaymentH handles GET /api/v1/payments/{payment_id}
func (h *PaymentHandler) GetPaymentH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	if !h.authorize(w, func(a PaymentAccess) error { return a.CanView(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	p, err := h.paymentUseCases.GetPayment(r.Context(), orgID, paymentID)
	if err != nil {
		if err == domain.ErrPaymentNotFound {
			writeJSON(w, ErrorResponse{Error: Error{Code: "PAYMENT_NOT_FOUND", Message: "Payment not found"}}, http.StatusNotFound)
			return
		}
		writeFailure(w, "PAYMENT_GET_FAILED", err)
		return
	}

	writeJSON(w, paymentResponse(p), http.StatusOK)
}

// CancelPaymentH handles POST /api/v1/payments/{payment_id}/cancel
func (h *PaymentHandler) CancelPaymentH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")
	if !h.authorize(w, func(a PaymentAccess) error { return a.CanView(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	p, err := h.paymentUseCases.CancelPayment(r.Context(), orgID, actorID, paymentID, idempotencyKey)
	if err != nil {
		writeFailure(w, "PAYMENT_CANCEL_FAILED", err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"payment_id":   p.ID,
		"status":       string(p.Status),
		"cancelled_at": p.CancelledAt,
	}, http.StatusOK)
}

// CapturePaymentH handles POST /api/v1/payments/{payment_id}/capture
func (h *PaymentHandler) CapturePaymentH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")

	var req struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}

	var amount *domain.Money
	if req.AmountMinor > 0 {
		amount = &domain.Money{AmountMinor: req.AmountMinor, Currency: req.Currency}
		if amount.Currency == "" {
			amount.Currency = "USD"
		}
	}

	if !h.authorize(w, func(a PaymentAccess) error { return a.CanManage(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	p, err := h.paymentUseCases.CapturePayment(r.Context(), orgID, actorID, paymentID, idempotencyKey, amount)
	if err != nil {
		writeFailure(w, "PAYMENT_CAPTURE_FAILED", err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"payment_id":  p.ID,
		"status":      string(p.Status),
		"captured_at": p.CapturedAt,
	}, http.StatusOK)
}

// RefundPaymentH handles POST /api/v1/payments/{payment_id}/refund
func (h *PaymentHandler) RefundPaymentH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")

	var req struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}

	var amount *domain.Money
	if req.AmountMinor > 0 {
		amount = &domain.Money{AmountMinor: req.AmountMinor, Currency: req.Currency}
		if amount.Currency == "" {
			amount.Currency = "USD"
		}
	}

	if !h.authorize(w, func(a PaymentAccess) error { return a.CanManage(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	p, refund, err := h.paymentUseCases.RefundPayment(r.Context(), orgID, actorID, paymentID, idempotencyKey, amount)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRefundAlreadyExists):
			writeJSON(w, ErrorResponse{Error: Error{Code: "REFUND_ALREADY_EXISTS", Message: "A refund with this key already exists"}}, http.StatusConflict)
		case errors.Is(err, payment.ErrRefundOutcomeUnknown) && refund != nil:
			// Neither a success nor a failure: the refund is recorded as pending until the provider confirms it.
			writeJSON(w, map[string]interface{}{"payment_id": p.ID, "status": string(p.Status), "refund_id": refund.ID,
				"refund_status": string(refund.Status), "refund_amount": refund.Amount.AmountMinor, "outcome": "unknown"}, http.StatusAccepted)
		case errors.Is(err, payment.ErrRefundRefused):
			writeJSON(w, ErrorResponse{Error: Error{Code: "REFUND_REFUSED", Message: "The payment provider refused or does not offer this refund"}}, http.StatusUnprocessableEntity)
		case errors.Is(err, domain.ErrIdempotencyConflict):
			writeJSON(w, ErrorResponse{Error: Error{Code: "IDEMPOTENCY_CONFLICT", Message: "This key was used for a different request"}}, http.StatusConflict)
		case errors.Is(err, domain.ErrRefundExceedsRemaining):
			writeJSON(w, ErrorResponse{Error: Error{Code: "REFUND_EXCEEDS_REMAINING", Message: "The refund amount exceeds what is left to refund"}}, http.StatusConflict)
		default:
			writeFailure(w, "PAYMENT_REFUND_FAILED", err)
		}
		return
	}

	result := map[string]interface{}{
		"payment_id": p.ID,
		"status":     string(p.Status),
	}
	if refund != nil {
		result["refund_id"] = refund.ID
		result["refund_status"] = string(refund.Status)
		result["refund_amount"] = refund.Amount.AmountMinor
	}
	writeJSON(w, result, http.StatusCreated)
}

// GetRefundH handles GET /api/v1/payments/{payment_id}/refunds/{refund_id}
func (h *PaymentHandler) GetRefundH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}

	refundID := r.PathValue("refund_id")
	if refundID == "" {
		refundID = r.URL.Query().Get("refund_id")
	}
	if refundID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_PARAMS", Message: "refund_id required"}}, http.StatusBadRequest)
		return
	}

	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	if !h.authorize(w, func(a PaymentAccess) error { return a.CanView(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	refunds, err := h.paymentUseCases.ListRefunds(r.Context(), orgID, paymentID, 0, 100)
	if err != nil {
		writeFailure(w, "REFUND_LIST_FAILED", err)
		return
	}

	for _, rf := range refunds {
		if rf.ID == refundID {
			writeJSON(w, refundResponse(rf), http.StatusOK)
			return
		}
	}

	writeJSON(w, ErrorResponse{Error: Error{Code: "REFUND_NOT_FOUND", Message: "Refund not found"}}, http.StatusNotFound)
}

// GetPaymentStatusH handles GET /api/v1/payments/{payment_id}/status
func (h *PaymentHandler) GetPaymentStatusH(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.orgIDFromQuery(w, r)
	if !ok {
		return
	}
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	paymentID, ok := h.paymentIDFromPath(w, r)
	if !ok {
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")

	if !h.authorize(w, func(a PaymentAccess) error { return a.CanView(r.Context(), actorID, orgID, paymentID) }) {
		return
	}

	p, err := h.paymentUseCases.GetPaymentStatus(r.Context(), orgID, actorID, paymentID, idempotencyKey)
	if err != nil {
		if err == domain.ErrPaymentNotFound {
			writeJSON(w, ErrorResponse{Error: Error{Code: "PAYMENT_NOT_FOUND", Message: "Payment not found"}}, http.StatusNotFound)
			return
		}
		writeFailure(w, "PAYMENT_STATUS_FAILED", err)
		return
	}

	writeJSON(w, paymentResponse(p), http.StatusOK)
}

// WebhookPaymentH handles POST /api/v1/webhooks/payments/{provider_code}
func (h *PaymentHandler) WebhookPaymentH(w http.ResponseWriter, r *http.Request) {
	orgID := r.URL.Query().Get("organization_id")
	if orgID == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_PARAMS", Message: "organization_id required"}}, http.StatusBadRequest)
		return
	}

	providerCode := r.PathValue("provider_code")
	if providerCode == "" {
		providerCode = r.URL.Query().Get("provider_code")
	}
	if providerCode == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_PARAMS", Message: "provider_code required"}}, http.StatusBadRequest)
		return
	}

	body, err := readBody(r)
	if err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "WEBHOOK_READ_FAILED", Message: "Failed to read webhook body"}}, http.StatusBadRequest)
		return
	}

	signature := r.Header.Get("X-Signature")
	if signature == "" {
		signature = r.Header.Get("X-Payment-Signature")
	}
	if signature == "" {
		signature = r.Header.Get("Stripe-Signature")
	}
	// SasPay sends the signature and its timestamp in two headers.
	if sig := r.Header.Get("X-Webhook-Signature"); signature == "" && sig != "" {
		signature = "t=" + r.Header.Get("X-Webhook-Timestamp") + ",v1=" + sig
	}

	if h.webhookHandler == nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "WEBHOOK_HANDLER_UNAVAILABLE", Message: "Webhook handler not configured"}}, http.StatusServiceUnavailable)
		return
	}

	if err := h.webhookHandler.ProcessWebhook(r.Context(), orgID, providerCode, signature, body); err != nil {
		switch err {
		case domain.ErrWebhookSignatureInvalid:
			observability.SecurityEvents.Inc("payment_webhook_signature_invalid")
			writeJSON(w, ErrorResponse{Error: Error{Code: "WEBHOOK_SIGNATURE_INVALID", Message: "Invalid webhook signature"}}, http.StatusUnauthorized)
		case payment.ErrWebhookInProgress:
			// Not acknowledged: the provider sends it again.
			writeJSON(w, ErrorResponse{Error: Error{Code: "WEBHOOK_IN_PROGRESS", Message: "This event is being processed; send it again"}}, http.StatusConflict)
		case domain.ErrWebhookEventDuplicate:
			writeJSON(w, map[string]interface{}{"status": "duplicate"}, http.StatusOK)
		default:
			writeFailure(w, "WEBHOOK_PROCESSING_FAILED", err)
		}
		return
	}

	writeJSON(w, map[string]interface{}{"status": "accepted"}, http.StatusOK)
}

func isConflictError(err error) bool {
	return errors.Is(err, domain.ErrIdempotencyConflict)
}

// PaymentHttpHandlerInterface defines payment API methods for routing.
type PaymentHttpHandlerInterface interface {
	CreatePaymentH(w http.ResponseWriter, r *http.Request)
	GetPaymentH(w http.ResponseWriter, r *http.Request)
	CancelPaymentH(w http.ResponseWriter, r *http.Request)
	CapturePaymentH(w http.ResponseWriter, r *http.Request)
	RefundPaymentH(w http.ResponseWriter, r *http.Request)
	GetRefundH(w http.ResponseWriter, r *http.Request)
	GetPaymentStatusH(w http.ResponseWriter, r *http.Request)
	WebhookPaymentH(w http.ResponseWriter, r *http.Request)
}

func paymentResponse(p *domain.Payment) map[string]interface{} {
	return map[string]interface{}{
		"payment_id":          p.ID,
		"order_id":            p.OrderID,
		"status":              string(p.Status),
		"amount":              p.Amount.AmountMinor,
		"currency":            p.Amount.Currency,
		"payment_method_type": string(p.PaymentMethodType),
		"payment_method_id":   p.PaymentMethodID,
		"provider_id":         p.ProviderID,
		"provider_payment_id": p.ProviderPaymentID,
		"authorized_at":       p.AuthorizedAt,
		"captured_at":         p.CapturedAt,
		"cancelled_at":        p.CancelledAt,
		"failed_at":           p.FailedAt,
		"failure_reason":      p.FailureReason,
		"refunded_amount":     p.RefundedAmount.AmountMinor,
		"created_at":          formatTimestamp(p.CreatedAt),
		"updated_at":          formatTimestamp(p.UpdatedAt),
	}
}

func refundResponse(r *domain.Refund) map[string]interface{} {
	return map[string]interface{}{
		"refund_id":          r.ID,
		"payment_id":         r.PaymentID,
		"status":             string(r.Status),
		"amount":             r.Amount.AmountMinor,
		"currency":           r.Amount.Currency,
		"provider_refund_id": r.ProviderRefundID,
		"processed_at":       r.ProcessedAt,
		"failed_at":          r.FailedAt,
		"failure_reason":     r.FailureReason,
		"created_at":         formatTimestamp(r.CreatedAt),
		"updated_at":         formatTimestamp(r.UpdatedAt),
	}
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(r.Body)
}

func formatTimestamp(ts int64) string {
	if ts == 0 {
		return ""
	}
	return strconv.FormatInt(ts, 10)
}
