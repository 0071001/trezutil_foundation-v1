package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/trezutil/trezutil/internal/domain"
)

// AdminNegotiationReader supplies the negotiations of the administration console. It only reads.
type AdminNegotiationReader interface {
	ListNegotiations(ctx context.Context, f domain.AdminListFilter, limit, offset int) ([]domain.AdminNegotiation, int, error)
	Negotiation(ctx context.Context, id string) (*domain.AdminNegotiationDetail, error)
}

// AdminNegotiationHandler serves GET /api/v1/admin/negotiations to admins and operators.
type AdminNegotiationHandler struct {
	reader AdminNegotiationReader
	users  domain.UserRepository
}

// NewAdminNegotiationHandler builds the handler.
func NewAdminNegotiationHandler(reader AdminNegotiationReader, users domain.UserRepository) *AdminNegotiationHandler {
	return &AdminNegotiationHandler{reader: reader, users: users}
}

// Register mounts the two read routes.
func (h *AdminNegotiationHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/negotiations", RequireRoles(h.users, h.list, domain.RoleAdmin, domain.RoleOperator))
	mux.HandleFunc("GET /api/v1/admin/negotiations/{id}", RequireRoles(h.users, h.get, domain.RoleAdmin, domain.RoleOperator))
}

var adminNegotiationStatuses = []string{"open", "unsuccessful", "soliciting", "negotiating", "awaiting_decision", "accepted", "rejected", "expired", "cancelled"}

func adminNegotiationJSON(n domain.AdminNegotiation) map[string]interface{} {
	return map[string]interface{}{
		"id": n.ID, "title": n.Title, "status": n.Status, "currency": n.Currency, "quantity": n.Quantity, "buyer_name": n.BuyerName,
		"suppliers": n.Suppliers, "answered": n.Answered, "best_unit_minor": n.BestUnitMinor, "order_id": n.OrderID,
		"deadline": isoTime(n.Deadline), "created_at": isoTime(n.CreatedAt), "updated_at": isoTime(n.UpdatedAt),
	}
}

func (h *AdminNegotiationHandler) list(w http.ResponseWriter, r *http.Request) {
	f, limit, offset, page, ok := listParams(w, r, adminNegotiationStatuses)
	if !ok {
		return
	}
	list, total, err := h.reader.ListNegotiations(r.Context(), f, limit, offset)
	if err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "ADMIN_QUERY_FAILED", Message: "The list could not be loaded"}}, http.StatusInternalServerError)
		return
	}
	items := make([]map[string]interface{}, 0, len(list))
	for _, n := range list {
		items = append(items, adminNegotiationJSON(n))
	}
	writeJSON(w, map[string]interface{}{"items": items, "total": total, "page": page, "page_size": limit}, http.StatusOK)
}

func (h *AdminNegotiationHandler) get(w http.ResponseWriter, r *http.Request) {
	d, err := h.reader.Negotiation(r.Context(), r.PathValue("id"))
	if errors.Is(err, domain.ErrNegotiationNotFound) {
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_FOUND", Message: "No such negotiation"}}, http.StatusNotFound)
		return
	}
	if err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "ADMIN_QUERY_FAILED", Message: "The negotiation could not be loaded"}}, http.StatusInternalServerError)
		return
	}
	participants := make([]map[string]interface{}, 0, len(d.Participants))
	for _, p := range d.Participants {
		participants = append(participants, map[string]interface{}{"id": p.ID, "organization_id": p.OrganizationID, "supplier_name": p.SupplierName,
			"listing_title": p.ListingTitle, "status": p.Status, "list_unit_minor": p.ListUnitMinor, "round": p.Round, "last_activity_at": isoTime(p.LastActivityAt)})
	}
	offers := make([]map[string]interface{}, 0, len(d.Offers))
	for _, o := range d.Offers {
		offer := map[string]interface{}{"participant_id": o.ParticipantID, "author": o.Author, "source": o.Source, "status": o.Status, "note": o.Note,
			"round": o.Round, "quantity": o.Quantity, "unit_minor": o.UnitMinor, "delivery_days": o.DeliveryDays, "created_at": isoTime(o.CreatedAt)}
		if o.ValidUntil != 0 {
			offer["valid_until"] = isoTime(o.ValidUntil)
		}
		offers = append(offers, offer)
	}
	events := make([]map[string]interface{}, 0, len(d.Events))
	for _, e := range d.Events {
		events = append(events, map[string]interface{}{"participant_id": e.ParticipantID, "actor": e.Actor, "kind": e.Kind, "created_at": isoTime(e.CreatedAt)})
	}
	messages := make([]map[string]interface{}, 0, len(d.Messages))
	for _, m := range d.Messages {
		messages = append(messages, map[string]interface{}{"participant_id": m.ParticipantID, "channel": m.Channel, "state": m.State,
			"attempts": m.Attempts, "created_at": isoTime(m.CreatedAt)})
	}
	out := adminNegotiationJSON(d.AdminNegotiation)
	out["max_rounds"], out["auto_counter"] = d.MaxRounds, d.AutoCounter
	out["participants"], out["offers"], out["events"], out["messages"] = participants, offers, events, messages
	writeJSON(w, out, http.StatusOK)
}
