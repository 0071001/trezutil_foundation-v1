package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/procurement"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// ProcurementHandler serves company buying, both sides. Every route needs a session; rights are the service's.
type ProcurementHandler struct{ svc *procurement.Service }

// NewProcurementHandler creates the handler.
func NewProcurementHandler(svc *procurement.Service) *ProcurementHandler {
	return &ProcurementHandler{svc: svc}
}

// Register adds the routes.
func (h *ProcurementHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/procurement/companies", h.companies)
	mux.HandleFunc("PUT /api/v1/procurement/companies", h.saveProfile)
	mux.HandleFunc("GET /api/v1/procurement/requests", h.list)
	mux.HandleFunc("POST /api/v1/procurement/requests", h.launch)
	mux.HandleFunc("GET /api/v1/procurement/requests/{id}", h.get)
	mux.HandleFunc("POST /api/v1/procurement/requests/{id}/{action}", h.act)
	mux.HandleFunc("GET /api/v1/procurement/invitations", h.received)
	mux.HandleFunc("GET /api/v1/procurement/invitations/{id}", h.invitation)
	mux.HandleFunc("POST /api/v1/procurement/invitations/{id}/quote", h.quote)
	mux.HandleFunc("POST /api/v1/procurement/invitations/{id}/decline", h.decline)
}

type jm = map[string]interface{}

func (h *ProcurementHandler) fail(w http.ResponseWriter, err error) {
	reply := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	var v *procurement.ValidationError
	switch {
	case errors.As(err, &v):
		reply(http.StatusBadRequest, "INVALID_"+v.Field, v.Reason)
	case errors.Is(err, domain.ErrInsufficientPermissions):
		reply(http.StatusForbidden, "FORBIDDEN", "Insufficient permissions")
	case errors.Is(err, domain.ErrProcNotFound):
		reply(http.StatusNotFound, "NOT_FOUND", "Not found")
	case errors.Is(err, domain.ErrProcState), errors.Is(err, domain.ErrProcChanged):
		reply(http.StatusConflict, "WRONG_STATE", err.Error())
	default:
		writeFailure(w, "PROCUREMENT_FAILED", err)
	}
}

// body reads a small JSON request.
func (h *ProcurementHandler) body(w http.ResponseWriter, r *http.Request, into interface{}) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(into); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Unreadable request"}}, http.StatusBadRequest)
		return false
	}
	return true
}

func procStamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func procProfileJSON(p *domain.ProcProfile) jm {
	if p == nil {
		return nil
	}
	return jm{"organization_id": p.OrganizationID, "legal_name": p.LegalName, "rccm": p.RCCM, "id_nat": p.IDNat, "nif": p.NIF, "address": p.Address,
		"min_quotes": p.MinQuotes, "min_response_hours": p.MinResponseHours, "second_approval": p.SecondApproval}
}

func procLinesJSON(list []domain.ProcLine) []jm {
	out := []jm{}
	for _, l := range list {
		out = append(out, jm{"id": l.ID, "position": l.Position, "designation": l.Designation, "quantity_x100": l.QuantityX100, "unit": l.Unit, "specs": l.Specs})
	}
	return out
}

func proFormaJSON(q *domain.ProcQuote) jm {
	if q == nil {
		return nil
	}
	return jm{"revision": q.Revision, "supplier_name": q.SupplierName, "rccm": q.RCCM, "id_nat": q.IDNat, "nif": q.NIF, "lines": q.Lines,
		"vat_bps": q.VATBps, "delivery_days": q.DeliveryDays, "validity_days": q.ValidityDays, "payment_terms": q.PaymentTerms, "note": q.Note,
		"subtotal_minor": q.SubtotalMinor, "vat_minor": q.VATMinor, "total_minor": q.TotalMinor, "complete": q.Complete, "submitted_at": procStamp(&q.SubmittedAt)}
}

// procRequestJSON is the buying organization's view of the header.
func procRequestJSON(r domain.ProcRequest) jm {
	return jm{"id": r.ID, "organization_id": r.OrganizationID, "number": r.Number, "title": r.Title, "status": r.Status, "currency": r.Currency,
		"delivery_place": r.DeliveryPlace, "delivery_date": r.DeliveryDate, "budget_minor": r.BudgetMinor, "conditions": r.Conditions,
		"min_quotes": r.MinQuotes, "second_approval": r.SecondApproval, "deadline": procStamp(&r.Deadline), "created_at": procStamp(&r.CreatedAt),
		"opened_at": procStamp(r.OpenedAt), "derogation": r.Derogation, "awarded_invitation": r.AwardedInvitation, "justification": r.Justification,
		"awarded_at": procStamp(r.AwardedAt), "approved_at": procStamp(r.ApprovedAt), "cancel_reason": r.CancelReason}
}

func (h *ProcurementHandler) companies(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Companies(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []jm{}
	for _, c := range list {
		out = append(out, jm{"organization_id": c.OrganizationID, "name": c.Name, "role": c.Role, "profile": procProfileJSON(c.Profile)})
	}
	writeJSON(w, jm{"items": out}, http.StatusOK)
}

func (h *ProcurementHandler) saveProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		OrganizationID   string `json:"organization_id"`
		LegalName        string `json:"legal_name"`
		RCCM             string `json:"rccm"`
		IDNat            string `json:"id_nat"`
		NIF              string `json:"nif"`
		Address          string `json:"address"`
		MinQuotes        int    `json:"min_quotes"`
		MinResponseHours int    `json:"min_response_hours"`
		SecondApproval   bool   `json:"second_approval"`
	}
	if !h.body(w, r, &in) {
		return
	}
	p, err := h.svc.SaveProfile(r.Context(), userID, domain.ProcProfile{OrganizationID: in.OrganizationID, LegalName: in.LegalName, RCCM: in.RCCM,
		IDNat: in.IDNat, NIF: in.NIF, Address: in.Address, MinQuotes: in.MinQuotes, MinResponseHours: in.MinResponseHours, SecondApproval: in.SecondApproval})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, procProfileJSON(p), http.StatusOK)
}

func (h *ProcurementHandler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.List(r.Context(), userID, r.URL.Query().Get("organization_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []jm{}
	for _, x := range list {
		item := procRequestJSON(x)
		item["invited"], item["answered"] = x.Invited, x.Answered
		out = append(out, item)
	}
	writeJSON(w, jm{"items": out}, http.StatusOK)
}

func (h *ProcurementHandler) launch(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		OrganizationID string    `json:"organization_id"`
		Title          string    `json:"title"`
		Currency       string    `json:"currency"`
		DeliveryPlace  string    `json:"delivery_place"`
		DeliveryDate   string    `json:"delivery_date"`
		BudgetMinor    int64     `json:"budget_minor"`
		Conditions     string    `json:"conditions"`
		Deadline       time.Time `json:"deadline"`
		Lines          []struct {
			Designation  string `json:"designation"`
			QuantityX100 int64  `json:"quantity_x100"`
			Unit         string `json:"unit"`
			Specs        string `json:"specs"`
		} `json:"lines"`
		Suppliers []struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		} `json:"suppliers"`
	}
	if !h.body(w, r, &in) {
		return
	}
	d := procurement.Draft{OrganizationID: in.OrganizationID, Title: in.Title, Currency: in.Currency, DeliveryPlace: in.DeliveryPlace,
		DeliveryDate: in.DeliveryDate, BudgetMinor: in.BudgetMinor, Conditions: in.Conditions, Deadline: in.Deadline}
	for _, l := range in.Lines {
		d.Lines = append(d.Lines, domain.ProcLine{Designation: l.Designation, QuantityX100: l.QuantityX100, Unit: l.Unit, Specs: l.Specs})
	}
	for _, s := range in.Suppliers {
		d.Invitees = append(d.Invitees, procurement.Invitee{Name: s.Name, Phone: s.Phone})
	}
	req, err := h.svc.Launch(r.Context(), userID, d)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, procRequestJSON(*req), http.StatusCreated)
}

func (h *ProcurementHandler) get(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	v, err := h.svc.Get(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := procRequestJSON(v.Request)
	out["lines"], out["level"], out["cheapest"] = procLinesJSON(v.Request.Lines), v.Level, v.Cheapest
	out["created_by_name"], out["opened_by_name"] = v.Names[v.Request.CreatedBy], v.Names[v.Request.OpenedBy]
	out["awarded_by_name"], out["approved_by_name"] = v.Names[v.Request.AwardedBy], v.Names[v.Request.ApprovedBy]
	out["awarded_by_me"] = v.Request.AwardedBy == userID
	responses := []jm{}
	for _, res := range v.Responses {
		responses = append(responses, jm{"invitation_id": res.Invitation.ID, "name": res.Invitation.Name, "phone": res.Invitation.Phone,
			"invited_at": procStamp(&res.Invitation.InvitedAt), "declined_at": procStamp(res.Invitation.DeclinedAt), "decline_reason": res.Invitation.DeclineReason,
			"answered": res.Answered, "answered_at": procStamp(res.AnsweredAt), "quote": proFormaJSON(res.Quote)})
	}
	events := []jm{}
	for _, e := range v.Events {
		events = append(events, jm{"kind": e.Kind, "detail": e.Detail, "at": procStamp(&e.At)})
	}
	out["responses"], out["events"] = responses, events
	writeJSON(w, out, http.StatusOK)
}

func (h *ProcurementHandler) act(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Deadline      time.Time `json:"deadline"`
		Name          string    `json:"name"`
		Phone         string    `json:"phone"`
		Reason        string    `json:"reason"`
		InvitationID  string    `json:"invitation_id"`
		Justification string    `json:"justification"`
		NoConflict    bool      `json:"no_conflict"`
	}
	if !h.body(w, r, &in) {
		return
	}
	id, ctx := r.PathValue("id"), r.Context()
	var err error
	switch r.PathValue("action") {
	case "extend":
		err = h.svc.Extend(ctx, userID, id, in.Deadline)
	case "invite":
		err = h.svc.Invite(ctx, userID, id, procurement.Invitee{Name: in.Name, Phone: in.Phone})
	case "open":
		err = h.svc.Open(ctx, userID, id, in.Reason)
	case "award":
		err = h.svc.Award(ctx, userID, id, in.InvitationID, in.Justification, in.NoConflict)
	case "approve":
		err = h.svc.Approve(ctx, userID, id)
	case "return":
		err = h.svc.Return(ctx, userID, id, in.Reason)
	case "cancel":
		err = h.svc.Cancel(ctx, userID, id, in.Reason)
	default:
		err = domain.ErrProcNotFound
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, jm{"ok": true}, http.StatusOK)
}

// procSupplierJSON never carries the budget, the other suppliers or their quotes: the view does not have them.
func procSupplierJSON(v procurement.SupplierView) jm {
	return jm{"invitation_id": v.Invitation.ID, "name": v.Invitation.Name, "buyer": v.Buyer, "number": v.Number, "title": v.Title, "currency": v.Currency,
		"delivery_place": v.Place, "delivery_date": v.Date, "conditions": v.Conditions, "deadline": procStamp(&v.Deadline), "open": v.Open,
		"declined": v.Invitation.DeclinedAt != nil, "result": v.Result, "lines": procLinesJSON(v.Lines), "quote": proFormaJSON(v.Quote)}
}

func (h *ProcurementHandler) received(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Received(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []jm{}
	for _, v := range list {
		out = append(out, procSupplierJSON(v))
	}
	writeJSON(w, jm{"items": out}, http.StatusOK)
}

func (h *ProcurementHandler) invitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	v, err := h.svc.Invitation(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, procSupplierJSON(*v), http.StatusOK)
}

func (h *ProcurementHandler) quote(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		SupplierName string                 `json:"supplier_name"`
		RCCM         string                 `json:"rccm"`
		IDNat        string                 `json:"id_nat"`
		NIF          string                 `json:"nif"`
		Lines        []domain.ProcQuoteLine `json:"lines"`
		VATBps       int                    `json:"vat_bps"`
		DeliveryDays int                    `json:"delivery_days"`
		ValidityDays int                    `json:"validity_days"`
		PaymentTerms string                 `json:"payment_terms"`
		Note         string                 `json:"note"`
	}
	if !h.body(w, r, &in) {
		return
	}
	q, err := h.svc.Submit(r.Context(), userID, r.PathValue("id"), domain.ProcQuote{SupplierName: in.SupplierName, RCCM: in.RCCM, IDNat: in.IDNat, NIF: in.NIF,
		Lines: in.Lines, VATBps: in.VATBps, DeliveryDays: in.DeliveryDays, ValidityDays: in.ValidityDays, PaymentTerms: in.PaymentTerms, Note: in.Note})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, proFormaJSON(q), http.StatusCreated)
}

func (h *ProcurementHandler) decline(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !h.body(w, r, &in) {
		return
	}
	if err := h.svc.Decline(r.Context(), userID, r.PathValue("id"), in.Reason); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, jm{"ok": true}, http.StatusOK)
}
