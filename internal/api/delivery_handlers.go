package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// DeliveryHandler serves the delivery engine (docs/architecture/DELIVERY_ENGINE.md). Authorization lives in the
// service: it answers "not found" for a delivery the caller has no part in.
type DeliveryHandler struct{ svc *delivery.Service }

// NewDeliveryHandler creates the handler.
func NewDeliveryHandler(svc *delivery.Service) *DeliveryHandler { return &DeliveryHandler{svc: svc} }

// ---- JSON shapes

type zoneJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FeeMinor int64  `json:"fee_minor"`
	Currency string `json:"currency"`
	Active   bool   `json:"active"`
	Sort     int    `json:"sort"`
	Platform bool   `json:"platform"`
}

func zoneOut(z *domain.DeliveryZone) zoneJSON {
	return zoneJSON{ID: z.ID, Name: z.Name, FeeMinor: z.FeeMinor, Currency: z.Currency, Active: z.Active, Sort: z.Sort, Platform: z.OrganizationID == nil}
}

type eventJSON struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Note  string `json:"note,omitempty"`
	At    int64  `json:"at"`
}

type deliveryJSON struct {
	ID               string      `json:"id"`
	OrderID          string      `json:"order_id"`
	Status           string      `json:"status"`
	Label            string      `json:"label"`
	Zone             string      `json:"zone"`
	FeeMinor         int64       `json:"fee_minor"`
	Currency         string      `json:"currency"`
	Address          string      `json:"address,omitempty"`
	ReceiverName     string      `json:"receiver_name,omitempty"`
	ReceiverPhone    string      `json:"receiver_phone,omitempty"`
	Note             string      `json:"note,omitempty"`
	Carrier          string      `json:"carrier,omitempty"`
	CarrierName      string      `json:"carrier_name,omitempty"`
	CarrierPhone     string      `json:"carrier_phone,omitempty"`
	CourierPayout    int64       `json:"courier_payout_minor,omitempty"`
	HandoverAttempts int         `json:"handover_attempts"`
	HandoverLocked   bool        `json:"handover_locked"`
	FailureReason    string      `json:"failure_reason,omitempty"`
	Code             string      `json:"handover_code,omitempty"`
	TrackToken       string      `json:"track_token,omitempty"`
	Events           []eventJSON `json:"events,omitempty"`
	CreatedAt        int64       `json:"created_at"`
	UpdatedAt        int64       `json:"updated_at"`
}

// Audiences decide what a person sees of a delivery.
const (
	forBuyer   = "buyer"
	forSeller  = "seller"
	forCourier = "courier"
)

func deliveryOut(d *domain.Delivery, audience string) deliveryJSON {
	out := deliveryJSON{ID: d.ID, OrderID: d.OrderID, Status: string(d.Status), Label: d.Status.Label(), Zone: d.ZoneName, FeeMinor: d.FeeMinor, Currency: d.Currency,
		Address: d.Address, ReceiverName: d.ReceiverName, ReceiverPhone: d.ReceiverPhone, Note: d.Note, Carrier: string(d.Carrier),
		CarrierName: d.CarrierName, CarrierPhone: d.CarrierPhone, HandoverAttempts: d.HandoverAttempts,
		HandoverLocked: d.HandoverAttempts >= domain.MaxHandoverAttempts, FailureReason: d.FailureReason,
		CreatedAt: d.CreatedAt.Unix(), UpdatedAt: d.UpdatedAt.Unix()}
	if audience == forCourier {
		out.CourierPayout = d.CourierPayout
	}
	return out
}

func detailOut(det *delivery.Detail, audience string) deliveryJSON {
	out := deliveryOut(det.Delivery, audience)
	if audience == forBuyer {
		out.Code = det.Code
		// What the buyer needs of the carrier: a name and a number to call.
		if det.Courier != nil {
			out.CarrierName, out.CarrierPhone = det.Courier.Name, det.Courier.Phone
		}
	}
	if audience == forSeller && det.Courier != nil {
		out.CarrierName, out.CarrierPhone = det.Courier.Name, det.Courier.Phone
	}
	for _, e := range det.Events {
		out.Events = append(out.Events, eventJSON{Kind: e.Kind, Label: domain.DeliveryStatus(e.Kind).Label(), Note: e.Note, At: e.CreatedAt.Unix()})
	}
	return out
}

func listOut(list []*domain.Delivery, audience string) []deliveryJSON {
	out := make([]deliveryJSON, 0, len(list))
	for _, d := range list {
		out = append(out, deliveryOut(d, audience))
	}
	return out
}

type courierJSON struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Phone          string   `json:"phone"`
	Vehicle        string   `json:"vehicle"`
	ZoneIDs        []string `json:"zone_ids"`
	Online         bool     `json:"online"`
	Approved       bool     `json:"approved"`
	DeliveriesDone int      `json:"deliveries_done"`
	OrganizationID string   `json:"organization_id,omitempty"`
}

func courierOut(c *domain.Courier) courierJSON {
	out := courierJSON{ID: c.ID, Name: c.Name, Phone: c.Phone, Vehicle: string(c.Vehicle), ZoneIDs: c.ZoneIDs, Online: c.Online, Approved: c.Approved, DeliveriesDone: c.DeliveriesDone}
	if c.OrganizationID != nil {
		out.OrganizationID = *c.OrganizationID
	}
	return out
}

// ---- errors

func deliveryFailure(w http.ResponseWriter, err error) {
	type rule struct {
		is     error
		status int
		code   string
	}
	for _, r := range []rule{
		{domain.ErrDeliveryNotFound, http.StatusNotFound, "DELIVERY_NOT_FOUND"},
		{domain.ErrDeliveryZoneNotFound, http.StatusNotFound, "ZONE_NOT_FOUND"},
		{domain.ErrCourierNotFound, http.StatusNotFound, "COURIER_NOT_FOUND"},
		{domain.ErrInsufficientPermissions, http.StatusForbidden, "FORBIDDEN"},
		{domain.ErrDeliveryNotYours, http.StatusForbidden, "NOT_YOURS"},
		{domain.ErrCourierNotApproved, http.StatusForbidden, "COURIER_NOT_APPROVED"},
		{domain.ErrCourierNotServingZone, http.StatusForbidden, "ZONE_NOT_SERVED"},
		{domain.ErrDeliveryNotOffered, http.StatusUnprocessableEntity, "DELIVERY_NOT_OFFERED"},
		{domain.ErrDeliveryOrderNotPayable, http.StatusConflict, "ORDER_NOT_PAID"},
		{domain.ErrDeliveryTaken, http.StatusConflict, "ALREADY_TAKEN"},
		{domain.ErrCourierBusy, http.StatusConflict, "COURIER_BUSY"},
		{domain.ErrInvalidDeliveryStep, http.StatusConflict, "INVALID_STEP"},
		{domain.ErrDeliveryAlreadyExists, http.StatusConflict, "DELIVERY_EXISTS"},
		{domain.ErrHandoverLocked, http.StatusLocked, "HANDOVER_LOCKED"},
		{domain.ErrHandoverCodeWrong, http.StatusUnprocessableEntity, "WRONG_CODE"},
		{domain.ErrInvalidDelivery, http.StatusBadRequest, "INVALID_DELIVERY"},
		{domain.ErrInvalidOrderTransition, http.StatusConflict, "ORDER_STEP_REFUSED"},
	} {
		if errors.Is(err, r.is) {
			writeJSON(w, ErrorResponse{Error: Error{Code: r.code, Message: err.Error()}}, r.status)
			return
		}
	}
	writeFailure(w, "DELIVERY_FAILED", err)
}

func userOrReject(w http.ResponseWriter, r *http.Request) (string, bool) {
	return auth.RequireUser(w, r)
}

func parseStatuses(raw string) []domain.DeliveryStatus {
	var out []domain.DeliveryStatus
	for _, s := range strings.Split(raw, ",") {
		if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
			out = append(out, domain.DeliveryStatus(s))
		}
	}
	return out
}

// ---- buyer

// OptionsH handles GET /delivery/options?organization_id= : the zones and fees a buyer can choose.
func (h *DeliveryHandler) OptionsH(w http.ResponseWriter, r *http.Request) {
	if _, ok := userOrReject(w, r); !ok {
		return
	}
	org := r.URL.Query().Get("organization_id")
	if org == "" {
		writeJSON(w, ErrorResponse{Error: Error{Code: "MISSING_ORGANIZATION", Message: "organization_id is required"}}, http.StatusBadRequest)
		return
	}
	opts, err := h.svc.Options(r.Context(), org)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	zones := make([]zoneJSON, 0, len(opts.Zones))
	for _, z := range opts.Zones {
		zones = append(zones, zoneOut(z))
	}
	writeJSON(w, map[string]any{"offers": opts.Offers, "zones": zones}, http.StatusOK)
}

// ForOrderH handles GET /delivery/orders/{order_id} : the buyer's delivery of an order, with the handover code.
func (h *DeliveryHandler) ForOrderH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	det, err := h.svc.ForBuyer(r.Context(), userID, r.PathValue("order_id"))
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	out := detailOut(det, forBuyer)
	if !det.Delivery.Status.IsFinal() {
		out.TrackToken = h.svc.TrackToken(det.Delivery.ID, domain.PartyBuyer)
	}
	writeJSON(w, out, http.StatusOK)
}

// AttachH handles POST /delivery/orders/{order_id} {zone_id, address, receiver_name, receiver_phone, note}: the buyer
// asks for a delivery on an order not paid yet. The fee becomes a line of the order, which is returned priced again.
func (h *DeliveryHandler) AttachH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in delivery.PlaceInput
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	order, d, err := h.svc.Attach(r.Context(), userID, r.PathValue("order_id"), in)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"order_id": order.ID, "total": order.TotalAmount, "currency": order.Currency, "delivery": deliveryOut(d, forBuyer)}, http.StatusOK)
}

// MineH handles GET /delivery/mine : the buyer's deliveries.
func (h *DeliveryHandler) MineH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListForBuyer(r.Context(), userID, 50)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"deliveries": listOut(list, forBuyer)}, http.StatusOK)
}

// ---- seller

// SellerListH handles GET /delivery/seller?organization_id=&status=A,B .
func (h *DeliveryHandler) SellerListH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	list, err := h.svc.ListForSeller(r.Context(), userID, q.Get("organization_id"), parseStatuses(q.Get("status")), 100)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"deliveries": h.listOut(list, forSeller)}, http.StatusOK)
}

// SellerGetH handles GET /delivery/{id} for a member of the seller (the timeline included).
func (h *DeliveryHandler) SellerGetH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	det, err := h.svc.ForSeller(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, detailOut(det, forSeller), http.StatusOK)
}

// SellerStepH handles POST /delivery/{id}/{step} for the seller's steps:
// prepare, ready, self (carrier_name, carrier_phone), ask-courier, withdraw, retry, cancel (reason),
// deliver (code), fail (reason).
func (h *DeliveryHandler) SellerStepH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var body struct {
		CarrierName  string `json:"carrier_name"`
		CarrierPhone string `json:"carrier_phone"`
		Reason       string `json:"reason"`
		Code         string `json:"code"`
	}
	if r.ContentLength != 0 {
		if err := readJSONBody(r, &body); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
			return
		}
	}
	ctx, id := r.Context(), r.PathValue("id")
	var (
		d   *domain.Delivery
		err error
	)
	switch r.PathValue("step") {
	case "prepare":
		d, err = h.svc.StartPreparing(ctx, userID, id)
	case "ready":
		d, err = h.svc.MarkReady(ctx, userID, id)
	case "self":
		d, err = h.svc.DeliverMyself(ctx, userID, id, body.CarrierName, body.CarrierPhone)
	case "ask-courier":
		d, err = h.svc.AskCourier(ctx, userID, id)
	case "withdraw":
		d, err = h.svc.WithdrawRequest(ctx, userID, id)
	case "retry":
		d, err = h.svc.Retry(ctx, userID, id)
	case "cancel":
		d, err = h.svc.Cancel(ctx, userID, id, body.Reason)
	case "deliver":
		d, err = h.svc.MarkDelivered(ctx, userID, id, body.Code)
	case "fail":
		d, err = h.svc.MarkFailed(ctx, userID, id, body.Reason)
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "UNKNOWN_STEP", Message: "Unknown step"}}, http.StatusNotFound)
		return
	}
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, h.deliveryOut(d, forSeller), http.StatusOK)
}

// SettingsH handles GET and PUT /delivery/settings?organization_id= .
func (h *DeliveryHandler) SettingsH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	org := r.URL.Query().Get("organization_id")
	if r.Method == http.MethodPut {
		var in struct {
			Offers         bool `json:"offers"`
			SelfDelivery   bool `json:"self_delivery"`
			CourierAllowed bool `json:"courier_allowed"`
		}
		if err := readJSONBody(r, &in); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
			return
		}
		if err := h.svc.SaveSettings(r.Context(), userID, domain.DeliverySettings{OrganizationID: org, Offers: in.Offers, SelfDelivery: in.SelfDelivery, CourierAllowed: in.CourierAllowed}); err != nil {
			deliveryFailure(w, err)
			return
		}
	}
	set, err := h.svc.SettingsFor(r.Context(), userID, org)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"offers": set.Offers, "self_delivery": set.SelfDelivery, "courier_allowed": set.CourierAllowed}, http.StatusOK)
}

type zoneIn struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FeeMinor int64  `json:"fee_minor"`
	Currency string `json:"currency"`
	Active   *bool  `json:"active"`
	Sort     int    `json:"sort"`
}

// ZonesH handles GET and POST /delivery/zones?organization_id= : a seller's own zones. With no organization_id the
// platform zones are meant (staff only to change).
func (h *DeliveryHandler) ZonesH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var orgPtr *string
	if org := r.URL.Query().Get("organization_id"); org != "" {
		orgPtr = &org
	}
	if r.Method == http.MethodPost {
		var in zoneIn
		if err := readJSONBody(r, &in); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
			return
		}
		active := in.Active == nil || *in.Active
		if _, err := h.svc.SaveZone(r.Context(), userID, orgPtr, in.ID, in.Name, in.FeeMinor, in.Currency, active, in.Sort); err != nil {
			deliveryFailure(w, err)
			return
		}
	}
	var (
		zones []*domain.DeliveryZone
		err   error
	)
	if orgPtr != nil {
		zones, err = h.svc.ZonesOf(r.Context(), userID, *orgPtr)
	} else {
		zones, err = h.svc.PlatformZones(r.Context())
	}
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	out := make([]zoneJSON, 0, len(zones))
	for _, z := range zones {
		out = append(out, zoneOut(z))
	}
	writeJSON(w, map[string]any{"zones": out}, http.StatusOK)
}

// ---- courier

// CourierRegisterH handles POST /delivery/couriers : become a courier (an admin approves).
func (h *DeliveryHandler) CourierRegisterH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in struct {
		Name    string   `json:"name"`
		Phone   string   `json:"phone"`
		Vehicle string   `json:"vehicle"`
		ZoneIDs []string `json:"zone_ids"`
		// OrganizationID: work for this delivery company (the caller must act for it).
		OrganizationID string `json:"organization_id"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	var org *string
	if in.OrganizationID != "" {
		org = &in.OrganizationID
	}
	c, err := h.svc.RegisterCourier(r.Context(), userID, in.Name, in.Phone, domain.VehicleType(strings.ToUpper(in.Vehicle)), in.ZoneIDs, org)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, courierOut(c), http.StatusCreated)
}

// CourierMeH handles GET /delivery/couriers/me .
func (h *DeliveryHandler) CourierMeH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	c, err := h.svc.MyCourier(r.Context(), userID)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, courierOut(c), http.StatusOK)
}

// CourierOnlineH handles POST /delivery/couriers/me/online {online}.
func (h *DeliveryHandler) CourierOnlineH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in struct {
		Online bool `json:"online"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	c, err := h.svc.SetOnline(r.Context(), userID, in.Online)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, courierOut(c), http.StatusOK)
}

// CourierZonesH handles POST /delivery/couriers/me/zones {zone_ids}.
func (h *DeliveryHandler) CourierZonesH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in struct {
		ZoneIDs []string `json:"zone_ids"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	c, err := h.svc.UpdateCourierZones(r.Context(), userID, in.ZoneIDs)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, courierOut(c), http.StatusOK)
}

// CourierBoardH handles GET /delivery/couriers/board : what waits in the courier's zones.
func (h *DeliveryHandler) CourierBoardH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	board, err := h.svc.Board(r.Context(), userID)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	type item struct {
		ID          string `json:"id"`
		Zone        string `json:"zone"`
		FeeMinor    int64  `json:"fee_minor"`
		PayoutMinor int64  `json:"payout_minor"`
		Currency    string `json:"currency"`
		WaitingFrom int64  `json:"waiting_from"`
	}
	out := make([]item, 0, len(board))
	for _, b := range board {
		out = append(out, item{ID: b.ID, Zone: b.ZoneName, FeeMinor: b.FeeMinor, PayoutMinor: b.PayoutMinor, Currency: b.Currency, WaitingFrom: b.WaitingSince.Unix()})
	}
	writeJSON(w, map[string]any{"board": out}, http.StatusOK)
}

// CourierMineH handles GET /delivery/couriers/deliveries?active=1 .
func (h *DeliveryHandler) CourierMineH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	list, err := h.svc.MyDeliveries(r.Context(), userID, r.URL.Query().Get("active") == "1")
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"deliveries": h.listOut(list, forCourier)}, http.StatusOK)
}

// CourierStepH handles POST /delivery/{id}/courier/{step}: claim, release, pickup, confirm (code), missed (reason).
func (h *DeliveryHandler) CourierStepH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
		Code   string `json:"code"`
	}
	if r.ContentLength != 0 {
		if err := readJSONBody(r, &body); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
			return
		}
	}
	ctx, id := r.Context(), r.PathValue("id")
	var (
		d   *domain.Delivery
		err error
	)
	switch r.PathValue("step") {
	case "claim":
		d, err = h.svc.Claim(ctx, userID, id)
	case "release":
		d, err = h.svc.Release(ctx, userID, id)
	case "pickup":
		d, err = h.svc.PickUp(ctx, userID, id)
	case "confirm":
		d, err = h.svc.Confirm(ctx, userID, id, body.Code)
	case "missed":
		d, err = h.svc.Missed(ctx, userID, id, body.Reason)
	default:
		writeJSON(w, ErrorResponse{Error: Error{Code: "UNKNOWN_STEP", Message: "Unknown step"}}, http.StatusNotFound)
		return
	}
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, h.deliveryOut(d, forCourier), http.StatusOK)
}

// ---- staff

// ProviderCouriersH handles GET /delivery/provider/couriers?organization_id= : the couriers of a delivery company.
func (h *DeliveryHandler) ProviderCouriersH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ProviderCouriers(r.Context(), userID, r.URL.Query().Get("organization_id"))
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	out := make([]courierJSON, 0, len(list))
	for _, c := range list {
		out = append(out, courierOut(c))
	}
	writeJSON(w, map[string]any{"couriers": out}, http.StatusOK)
}

// AdminCouriersH handles GET /delivery/admin/couriers?approved=0|1 .
func (h *DeliveryHandler) AdminCouriersH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var approved *bool
	switch r.URL.Query().Get("approved") {
	case "1":
		t := true
		approved = &t
	case "0":
		f := false
		approved = &f
	}
	list, err := h.svc.Couriers(r.Context(), userID, approved)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	out := make([]courierJSON, 0, len(list))
	for _, c := range list {
		out = append(out, courierOut(c))
	}
	writeJSON(w, map[string]any{"couriers": out}, http.StatusOK)
}

// AdminApproveH handles POST /delivery/admin/couriers/{id}/approve {approved}.
func (h *DeliveryHandler) AdminApproveH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in struct {
		Approved bool `json:"approved"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	c, err := h.svc.ApproveCourier(r.Context(), userID, r.PathValue("id"), in.Approved)
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, courierOut(c), http.StatusOK)
}

// Register adds the delivery routes to a mux. Literal segments win over wildcards, so /delivery/mine is never read
// as a delivery id.
func (h *DeliveryHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/delivery/options", h.OptionsH)
	mux.HandleFunc("GET /api/v1/delivery/mine", h.MineH)
	mux.HandleFunc("GET /api/v1/delivery/orders/{order_id}", h.ForOrderH)
	mux.HandleFunc("POST /api/v1/delivery/orders/{order_id}", h.AttachH)
	mux.HandleFunc("GET /api/v1/delivery/seller", h.SellerListH)
	mux.HandleFunc("GET /api/v1/delivery/settings", h.SettingsH)
	mux.HandleFunc("PUT /api/v1/delivery/settings", h.SettingsH)
	mux.HandleFunc("GET /api/v1/delivery/zones", h.ZonesH)
	mux.HandleFunc("POST /api/v1/delivery/zones", h.ZonesH)
	mux.HandleFunc("POST /api/v1/delivery/couriers", h.CourierRegisterH)
	mux.HandleFunc("GET /api/v1/delivery/couriers/me", h.CourierMeH)
	mux.HandleFunc("POST /api/v1/delivery/couriers/me/online", h.CourierOnlineH)
	mux.HandleFunc("POST /api/v1/delivery/couriers/me/zones", h.CourierZonesH)
	mux.HandleFunc("GET /api/v1/delivery/couriers/board", h.CourierBoardH)
	mux.HandleFunc("GET /api/v1/delivery/couriers/deliveries", h.CourierMineH)
	mux.HandleFunc("GET /api/v1/delivery/provider/couriers", h.ProviderCouriersH)
	mux.HandleFunc("GET /api/v1/delivery/admin/couriers", h.AdminCouriersH)
	mux.HandleFunc("POST /api/v1/delivery/admin/couriers/{id}/approve", h.AdminApproveH)
	mux.HandleFunc("GET /api/v1/delivery/track/{token}", h.TrackH)
	mux.HandleFunc("POST /api/v1/delivery/track/{token}", h.TrackPositionH)
	mux.HandleFunc("POST /api/v1/delivery/position/{id}", h.PositionH)
	mux.HandleFunc("GET /api/v1/delivery/live/{id}", h.LiveH)
	mux.HandleFunc("POST /api/v1/delivery/{id}/courier/{step}", h.CourierStepH)
	mux.HandleFunc("POST /api/v1/delivery/{id}/{step}", h.SellerStepH)
	mux.HandleFunc("GET /api/v1/delivery/{id}", h.SellerGetH)
}

type positionJSON struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM int     `json:"accuracy_m"`
	At        int64   `json:"at"`
}

func positionOut(p *domain.DeliveryPosition) *positionJSON {
	if p == nil {
		return nil
	}
	return &positionJSON{Lat: p.Latitude, Lng: p.Longitude, AccuracyM: p.AccuracyM, At: p.At.Unix()}
}

// PositionH handles POST /delivery/position/{id} {lat, lng, accuracy_m}: the buyer or the carrier says where they are.
func (h *DeliveryHandler) PositionH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	var in struct {
		Lat       float64 `json:"lat"`
		Lng       float64 `json:"lng"`
		AccuracyM int     `json:"accuracy_m"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	if err := h.svc.ReportPosition(r.Context(), userID, r.PathValue("id"), in.Lat, in.Lng, in.AccuracyM); err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "recorded"}, http.StatusOK)
}

// LiveH handles GET /delivery/live/{id}: the other side's last position, for the map. Poll it every few seconds.
func (h *DeliveryHandler) LiveH(w http.ResponseWriter, r *http.Request) {
	userID, ok := userOrReject(w, r)
	if !ok {
		return
	}
	live, err := h.svc.LiveFor(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{
		"status": string(live.Status), "label": live.Status.Label(), "you": live.You, "other": positionOut(live.Other),
		"mine": positionOut(live.Mine), "stale": live.Stale, "address": live.Address,
		"other_name": live.OtherName, "other_phone": live.OtherPhone,
	}, http.StatusOK)
}

// TrackH handles GET /delivery/track/{token} (no sign-in): the live map of a tracking link sent on WhatsApp.
func (h *DeliveryHandler) TrackH(w http.ResponseWriter, r *http.Request) {
	live, err := h.svc.LiveByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		deliveryFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{
		"status": string(live.Status), "label": live.Status.Label(), "you": live.You, "other": positionOut(live.Other),
		"mine": positionOut(live.Mine), "stale": live.Stale, "address": live.Address,
		"other_name": live.OtherName, "other_phone": live.OtherPhone,
	}, http.StatusOK)
}

// TrackPositionH handles POST /delivery/track/{token} (no sign-in).
func (h *DeliveryHandler) TrackPositionH(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lat       float64 `json:"lat"`
		Lng       float64 `json:"lng"`
		AccuracyM int     `json:"accuracy_m"`
	}
	if err := readJSONBody(r, &in); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	if err := h.svc.ReportByToken(r.Context(), r.PathValue("token"), in.Lat, in.Lng, in.AccuracyM); err != nil {
		deliveryFailure(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "recorded"}, http.StatusOK)
}

// deliveryOut shapes a delivery for its audience; whoever carries it also gets the link of the live map.
func (h *DeliveryHandler) deliveryOut(d *domain.Delivery, audience string) deliveryJSON {
	out := deliveryOut(d, audience)
	carrying := d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit
	if carrying && (audience == forCourier || (audience == forSeller && d.Carrier == domain.CarrierSeller)) {
		out.TrackToken = h.svc.TrackToken(d.ID, domain.PartyCourier)
	}
	return out
}

func (h *DeliveryHandler) listOut(list []*domain.Delivery, audience string) []deliveryJSON {
	out := make([]deliveryJSON, 0, len(list))
	for _, d := range list {
		out = append(out, h.deliveryOut(d, audience))
	}
	return out
}
