package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// FoodOrderHandler serves the cart, the customer's orders and the restaurant's order board. Rights are checked by the
// service; only a quote (which creates nothing) is open to a visitor.
type FoodOrderHandler struct {
	svc *food.Ordering
	*FoodHandler
}

// NewFoodOrderHandler creates the handler.
func NewFoodOrderHandler(svc *food.Ordering) *FoodOrderHandler {
	return &FoodOrderHandler{svc: svc, FoodHandler: &FoodHandler{svc: svc.Service}}
}

// RegisterOrders adds the ordering routes.
func (h *FoodOrderHandler) RegisterOrders(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/food/quote", h.quote)
	mux.HandleFunc("POST /api/v1/food/orders", h.place)
	mux.HandleFunc("GET /api/v1/food/orders", h.myOrders)
	mux.HandleFunc("GET /api/v1/food/orders/{order_id}", h.order)
	mux.HandleFunc("POST /api/v1/food/orders/{order_id}/cancel", h.cancel)
	mux.HandleFunc("POST /api/v1/food/orders/{order_id}/{action}", h.act)
	mux.HandleFunc("GET /api/v1/food/restaurants/{store_id}/orders", h.board)
}

func (h *FoodOrderHandler) failOrder(w http.ResponseWriter, err error) {
	reply := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	switch {
	case errors.Is(err, domain.ErrFoodNotOrderable):
		reply(http.StatusConflict, "CART_REFUSED", err.Error())
	case errors.Is(err, domain.ErrFoodOrderNotFound):
		reply(http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found")
	case errors.Is(err, domain.ErrFoodWrongState):
		reply(http.StatusConflict, "ORDER_MOVED", "The order is no longer in that state")
	case errors.Is(err, domain.ErrWrongProofCode):
		reply(http.StatusBadRequest, "WRONG_CODE", "That code is not right")
	case errors.Is(err, domain.ErrIdempotencyConflict):
		reply(http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
	default:
		h.fail(w, err)
	}
}

func quoteJSON(q *food.Quote) map[string]interface{} {
	lines := make([]map[string]interface{}, 0, len(q.Lines))
	for _, l := range q.Lines {
		options := make([]string, 0, len(l.Options))
		for _, o := range l.Options {
			options = append(options, o.Name)
		}
		lines = append(lines, map[string]interface{}{"listing_id": l.ListingID, "title": l.Title, "quantity": l.Quantity,
			"unit_minor": l.UnitMinor, "line_minor": l.LineMinor, "options": options, "note": l.Note})
	}
	zones := make([]map[string]interface{}, 0, len(q.Zones))
	for _, z := range q.Zones {
		zones = append(zones, map[string]interface{}{"id": z.ID, "name": z.Name, "fee_minor": z.FeeMinor})
	}
	return map[string]interface{}{"restaurant": q.Restaurant.Name, "mode": q.Mode, "lines": lines, "subtotal_minor": q.SubtotalMinor,
		"fee_minor": q.FeeMinor, "total_minor": q.TotalMinor, "currency": q.Currency, "prep_minutes": q.PrepMinutes, "zones": zones}
}

// foodOrderJSON shows an order; the pickup code goes to its customer only.
func (h *FoodOrderHandler) foodOrderJSON(f domain.FoodOrder, viewer string) map[string]interface{} {
	out := map[string]interface{}{"order_id": f.OrderID, "store_id": f.StoreID, "restaurant": f.RestaurantName, "mode": f.Mode,
		"status": f.Status, "summary": f.Summary, "note": f.Note, "total_minor": f.TotalMinor, "currency": f.Currency,
		"prep_minutes": f.PrepMinutes, "reason": f.Reason, "refund_state": f.RefundState, "created_at": f.CreatedAt.Format(time.RFC3339)}
	if f.AcceptDeadline != nil {
		out["accept_deadline"] = f.AcceptDeadline.Format(time.RFC3339)
	}
	if f.AcceptedAt != nil && f.PrepMinutes > 0 {
		out["ready_by"] = f.AcceptedAt.Add(time.Duration(f.PrepMinutes) * time.Minute).Format(time.RFC3339)
	}
	if viewer == f.CustomerID && f.Mode == domain.FoodPickup && (f.Status == domain.FoodPreparing || f.Status == domain.FoodReady) {
		out["pickup_code"] = h.svc.PickupCode(f.OrderID)
	}
	return out
}

func (h *FoodOrderHandler) quote(w http.ResponseWriter, r *http.Request) {
	var cart food.Cart
	if err := readJSONBody(r, &cart); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	q, err := h.svc.Quote(r.Context(), cart)
	if err != nil {
		h.failOrder(w, err)
		return
	}
	writeJSON(w, quoteJSON(q), http.StatusOK)
}

func (h *FoodOrderHandler) place(w http.ResponseWriter, r *http.Request) {
	var in food.Checkout
	userID, ok := foodCaller(w, r, &in)
	if !ok {
		return
	}
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")
	if in.IdempotencyKey == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "Idempotency-Key is required"}}, http.StatusBadRequest)
		return
	}
	f, err := h.svc.Place(r.Context(), userID, in)
	if err != nil {
		h.failOrder(w, err)
		return
	}
	writeJSON(w, h.foodOrderJSON(*f, userID), http.StatusCreated)
}

func (h *FoodOrderHandler) list(w http.ResponseWriter, list []domain.FoodOrder, viewer string) {
	items := make([]map[string]interface{}, 0, len(list))
	for _, f := range list {
		items = append(items, h.foodOrderJSON(f, viewer))
	}
	writeJSON(w, map[string]interface{}{"orders": items}, http.StatusOK)
}

func (h *FoodOrderHandler) myOrders(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.MyOrders(r.Context(), userID)
	if err != nil {
		h.failOrder(w, err)
		return
	}
	h.list(w, list, userID)
}

func (h *FoodOrderHandler) board(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Board(r.Context(), userID, r.PathValue("store_id"))
	if err != nil {
		h.failOrder(w, err)
		return
	}
	h.list(w, list, userID)
}

func (h *FoodOrderHandler) answer(w http.ResponseWriter, f *domain.FoodOrder, viewer string, err error) {
	if err != nil {
		h.failOrder(w, err)
		return
	}
	writeJSON(w, h.foodOrderJSON(*f, viewer), http.StatusOK)
}

func (h *FoodOrderHandler) order(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	f, err := h.svc.Get(r.Context(), userID, r.PathValue("order_id"))
	h.answer(w, f, userID, err)
}

func (h *FoodOrderHandler) cancel(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	f, err := h.svc.Cancel(r.Context(), userID, r.PathValue("order_id"))
	h.answer(w, f, userID, err)
}

// act is the restaurant's answer: accept, reject, ready, handover.
func (h *FoodOrderHandler) act(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		PrepMinutes int    `json:"prep_minutes"`
		Reason      string `json:"reason"`
		Code        string `json:"code"`
	}
	_ = readJSONBody(r, &body)
	id := r.PathValue("order_id")
	var f *domain.FoodOrder
	var err error
	switch r.PathValue("action") {
	case "accept":
		f, err = h.svc.Accept(r.Context(), userID, id, body.PrepMinutes)
	case "reject":
		f, err = h.svc.Reject(r.Context(), userID, id, body.Reason)
	case "ready":
		f, err = h.svc.Ready(r.Context(), userID, id)
	case "handover":
		f, err = h.svc.Handover(r.Context(), userID, id, body.Code)
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_FOUND", Message: "Unknown action"}}, http.StatusNotFound)
		return
	}
	h.answer(w, f, userID, err)
}
