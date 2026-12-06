// Package delivery is the delivery engine: zones and fees, couriers, the seller's steps and the handover code.
// See docs/architecture/DELIVERY_ENGINE.md.
package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// OrderFlow is what the engine needs from the order lifecycle; the seller's steps drive the order so nobody
// has to do the same thing twice.
type OrderFlow interface {
	Order(ctx context.Context, id string) (*domain.Order, error)
	// Prepare takes a paid order to PROCESSING (confirming it first when needed).
	Prepare(ctx context.Context, actorID, orderID string) error
	// MarkReady takes a processing order to READY_FOR_FULFILLMENT.
	MarkReady(ctx context.Context, actorID, orderID string) error
	// Delivered marks the order fulfilled once the buyer's code was verified.
	Delivered(ctx context.Context, orderID string) error
	// AddLines adds the delivery fee to the buyer's order while it is not paid, and returns it priced again.
	AddLines(ctx context.Context, buyerID, orderID string, items []*domain.OrderItem) (*domain.Order, error)
}

// Members says who may act for a seller organization (owner, admin, manager, sales, or platform staff).
type Members interface {
	CanManage(ctx context.Context, organizationID, userID string) bool
	IsStaff(ctx context.Context, userID string) bool
}

// Service is the delivery engine.
type Service struct {
	repo       domain.DeliveryRepository
	orders     OrderFlow
	members    Members
	secret     []byte
	commission int
	now        func() time.Time
	phones     func(ctx context.Context, userID string) string
	portal     string
}

// New creates the service. The secret derives handover codes and must be at least 16 bytes; commissionBps is the
// platform's share of a courier fee (negative: the default of 10 %).
func New(repo domain.DeliveryRepository, orders OrderFlow, members Members, secret []byte, commissionBps int) (*Service, error) {
	if len(secret) < 16 {
		return nil, errors.New("delivery: the handover secret must be at least 16 bytes")
	}
	if commissionBps < 0 {
		commissionBps = domain.DefaultCommissionBps
	}
	return &Service{repo: repo, orders: orders, members: members, secret: secret, commission: commissionBps, now: time.Now}, nil
}

// ---------------------------------------------------------------- options and placing

// Options is what a buyer may choose when ordering from a seller.
type Options struct {
	Offers bool
	Zones  []*domain.DeliveryZone
}

// Options lists the zones a seller delivers to; none when the seller does not deliver.
func (s *Service) Options(ctx context.Context, orgID string) (*Options, error) {
	set, err := s.repo.GetSettings(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if !set.Offers {
		return &Options{}, nil
	}
	zones, err := s.repo.ZonesFor(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return &Options{Offers: len(zones) > 0, Zones: zones}, nil
}

// FeeLine returns the function that adds the delivery fee to an order as a line of its own, for the chosen zone.
func (s *Service) FeeLine(zoneID string) func(ctx context.Context, orgID, currency string) ([]*domain.OrderItem, error) {
	return func(ctx context.Context, orgID, currency string) ([]*domain.OrderItem, error) {
		zone, err := s.zoneOffered(ctx, orgID, zoneID)
		if err != nil {
			return nil, err
		}
		if zone.Currency != currency {
			return nil, fmt.Errorf("%w: the zone is priced in %s, the goods in %s", domain.ErrInvalidDelivery, zone.Currency, currency)
		}
		item := domain.NewOrderItem("", domain.DeliveryLinePrefix+zone.ID, "Livraison — "+zone.Name, 1, domain.NewMoney(zone.FeeMinor, zone.Currency), s.now().Unix())
		return []*domain.OrderItem{item}, nil
	}
}

func (s *Service) zoneOffered(ctx context.Context, orgID, zoneID string) (*domain.DeliveryZone, error) {
	opts, err := s.Options(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if !opts.Offers {
		return nil, domain.ErrDeliveryNotOffered
	}
	for _, z := range opts.Zones {
		if z.ID == zoneID {
			return z, nil
		}
	}
	return nil, domain.ErrDeliveryNotOffered
}

// Place records the delivery of an order its buyer just placed. Placing again returns the same delivery.
func (s *Service) Place(ctx context.Context, buyerID string, order *domain.Order, in PlaceInput) (*domain.Delivery, error) {
	if order == nil || order.CustomerID != buyerID {
		return nil, domain.ErrDeliveryNotYours
	}
	if existing, err := s.repo.FindDeliveryByOrder(ctx, order.ID); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrDeliveryNotFound) {
		return nil, err
	}
	zone, err := s.zoneOffered(ctx, order.OrganizationID, in.ZoneID)
	if err != nil {
		return nil, err
	}
	d, err := domain.NewDelivery(domain.NewDeliveryInput{OrderID: order.ID, OrganizationID: order.OrganizationID, BuyerID: buyerID, Zone: zone,
		Address: in.Address, ReceiverName: in.ReceiverName, ReceiverPhone: in.ReceiverPhone, Note: in.Note}, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateDelivery(ctx, d); err != nil {
		if errors.Is(err, domain.ErrDeliveryAlreadyExists) {
			return s.repo.FindDeliveryByOrder(ctx, order.ID)
		}
		return nil, err
	}
	s.event(ctx, d, string(domain.ParcelPlaced), buyerID, "")
	return d, nil
}

// PlaceInput is what the buyer writes.
type PlaceInput struct {
	ZoneID        string `json:"zone_id"`
	Address       string `json:"address"`
	ReceiverName  string `json:"receiver_name"`
	ReceiverPhone string `json:"receiver_phone"`
	Note          string `json:"note"`
}

// Attach adds a delivery to an order the buyer already placed and has not paid: the fee becomes a line of the order,
// which is returned priced again. It is how the chat asks for the delivery after the goods were chosen.
func (s *Service) Attach(ctx context.Context, buyerID, orderID string, in PlaceInput) (*domain.Order, *domain.Delivery, error) {
	order, err := s.orders.Order(ctx, orderID)
	if err != nil {
		return nil, nil, domain.ErrDeliveryNotFound
	}
	if order.CustomerID != buyerID {
		return nil, nil, domain.ErrDeliveryNotFound
	}
	if existing, err := s.repo.FindDeliveryByOrder(ctx, orderID); err == nil {
		return order, existing, nil // already attached: the same answer
	}
	lines, err := s.FeeLine(in.ZoneID)(ctx, order.OrganizationID, order.Currency)
	if err != nil {
		return nil, nil, err
	}
	d, err := s.Place(ctx, buyerID, order, in)
	if err != nil {
		return nil, nil, err
	}
	priced, err := s.orders.AddLines(ctx, buyerID, orderID, lines)
	if err != nil {
		// Without the fee in the order there is nothing to deliver: the delivery is withdrawn.
		_ = s.repo.DeleteUnpaid(ctx, d.ID)
		return nil, nil, err
	}
	return priced, d, nil
}

// ---------------------------------------------------------------- reading

// Detail is a delivery with its timeline. Code is set only for the buyer.
type Detail struct {
	Delivery *domain.Delivery
	Events   []*domain.DeliveryEvent
	Code     string
	Courier  *domain.Courier
}

// ForBuyer returns a buyer's delivery of an order, with the code to give on handover.
func (s *Service) ForBuyer(ctx context.Context, buyerID, orderID string) (*Detail, error) {
	d, err := s.repo.FindDeliveryByOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if d.BuyerID != buyerID {
		return nil, domain.ErrDeliveryNotFound // never confirm that someone else's delivery exists
	}
	det, err := s.detail(ctx, d)
	if err != nil {
		return nil, err
	}
	if !d.Status.IsFinal() && d.Status != domain.ParcelCancelled {
		det.Code = domain.HandoverCode(s.secret, d.ID)
	}
	return det, nil
}

// ForSeller returns a delivery to a member of the seller that owns it.
func (s *Service) ForSeller(ctx context.Context, actorID, deliveryID string) (*Detail, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	return s.detail(ctx, d)
}

func (s *Service) detail(ctx context.Context, d *domain.Delivery) (*Detail, error) {
	events, err := s.repo.Events(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	det := &Detail{Delivery: d, Events: events}
	if d.CourierID != nil {
		if c, err := s.repo.FindCourier(ctx, *d.CourierID); err == nil {
			det.Courier = c
		}
	}
	return det, nil
}

// ListForSeller lists a seller's deliveries; those not paid yet stay out of sight of the seller.
func (s *Service) ListForSeller(ctx context.Context, actorID, orgID string, statuses []domain.DeliveryStatus, limit int) ([]*domain.Delivery, error) {
	if !s.members.CanManage(ctx, orgID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	all, err := s.repo.ListForOrganization(ctx, orgID, statuses, limit)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, d := range all {
		if d.Status == domain.ParcelPlaced && !s.paid(ctx, d) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

// ListForBuyer lists a buyer's deliveries.
func (s *Service) ListForBuyer(ctx context.Context, buyerID string, limit int) ([]*domain.Delivery, error) {
	return s.repo.ListForBuyer(ctx, buyerID, limit)
}

func (s *Service) paid(ctx context.Context, d *domain.Delivery) bool {
	o, err := s.orders.Order(ctx, d.OrderID)
	return err == nil && orderIsPaid(o)
}

func orderIsPaid(o *domain.Order) bool {
	switch o.Status {
	case domain.OrderStatusPaid, domain.OrderStatusConfirmed, domain.OrderStatusProcessing, domain.OrderStatusReadyForFulfillment,
		domain.OrderStatusFulfilled, domain.OrderStatusCompleted:
		return true
	}
	return false
}

// ---------------------------------------------------------------- the seller's steps

func (s *Service) manage(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.repo.FindDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	if !s.members.CanManage(ctx, d.OrganizationID, actorID) {
		return nil, domain.ErrDeliveryNotFound
	}
	return d, nil
}

// StartPreparing: the seller starts packing a paid order.
func (s *Service) StartPreparing(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if !d.Status.CanMoveTo(domain.ParcelPreparing) {
		return nil, domain.ErrInvalidDeliveryStep
	}
	if !s.paid(ctx, d) {
		return nil, domain.ErrDeliveryOrderNotPayable
	}
	if err := s.orders.Prepare(ctx, actorID, d.OrderID); err != nil {
		return nil, err
	}
	return s.step(ctx, d, domain.ParcelPreparing, domain.DeliveryChange{}, actorID, "")
}

// MarkReady: the goods are packed and wait to leave.
func (s *Service) MarkReady(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if !d.Status.CanMoveTo(domain.ParcelReady) {
		return nil, domain.ErrInvalidDeliveryStep
	}
	if err := s.orders.MarkReady(ctx, actorID, d.OrderID); err != nil {
		return nil, err
	}
	return s.step(ctx, d, domain.ParcelReady, domain.DeliveryChange{}, actorID, "")
}

// DeliverMyself: the seller carries the goods (a person of its own, named for the buyer).
func (s *Service) DeliverMyself(ctx context.Context, actorID, deliveryID, carrierName, carrierPhone string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	set, err := s.repo.GetSettings(ctx, d.OrganizationID)
	if err != nil {
		return nil, err
	}
	if !set.SelfDelivery {
		return nil, fmt.Errorf("%w: this seller does not deliver itself", domain.ErrInvalidDelivery)
	}
	carrierName, carrierPhone = strings.TrimSpace(carrierName), strings.TrimSpace(carrierPhone)
	if carrierName == "" || len(carrierName) > 80 || len(carrierPhone) < 6 || len(carrierPhone) > 32 {
		return nil, fmt.Errorf("%w: who carries it, and their phone", domain.ErrInvalidDelivery)
	}
	if d.Status != domain.ParcelReady {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelInTransit, domain.DeliveryChange{Carrier: domain.CarrierSeller, CarrierName: &carrierName, CarrierPhone: &carrierPhone}, actorID, carrierName)
}

// AskCourier puts the delivery on the courier board.
func (s *Service) AskCourier(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	set, err := s.repo.GetSettings(ctx, d.OrganizationID)
	if err != nil {
		return nil, err
	}
	if !set.CourierAllowed {
		return nil, fmt.Errorf("%w: couriers are turned off for this seller", domain.ErrInvalidDelivery)
	}
	if d.Status != domain.ParcelReady {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelSeekingCourier, domain.DeliveryChange{}, actorID, "")
}

// WithdrawRequest takes the delivery off the board.
func (s *Service) WithdrawRequest(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Status != domain.ParcelSeekingCourier {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelReady, domain.DeliveryChange{}, actorID, "")
}

// Retry puts a missed delivery back to READY so it can be sent again.
func (s *Service) Retry(ctx context.Context, actorID, deliveryID string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Status != domain.ParcelFailed {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelReady, domain.DeliveryChange{ClearCourier: true}, actorID, "")
}

// Cancel stops a delivery that has not left. The order is cancelled and refunded through the order itself.
func (s *Service) Cancel(ctx context.Context, actorID, deliveryID, reason string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if !d.Status.CanMoveTo(domain.ParcelCancelled) {
		return nil, domain.ErrInvalidDeliveryStep
	}
	reason = clip(reason, domain.MaxDeliveryNoteLen)
	return s.step(ctx, d, domain.ParcelCancelled, domain.DeliveryChange{ClearCourier: d.CourierID != nil}, actorID, reason)
}

// MarkDelivered is the seller's own hand-over: it needs the buyer's code like any other.
func (s *Service) MarkDelivered(ctx context.Context, actorID, deliveryID, code string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Carrier != domain.CarrierSeller {
		return nil, domain.ErrDeliveryNotYours
	}
	return s.handover(ctx, d, actorID, code)
}

// MarkFailed: the goods could not be handed over (nobody there, refused, wrong address).
func (s *Service) MarkFailed(ctx context.Context, actorID, deliveryID, reason string) (*domain.Delivery, error) {
	d, err := s.manage(ctx, actorID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Carrier != domain.CarrierSeller {
		return nil, domain.ErrDeliveryNotYours
	}
	return s.fail(ctx, d, actorID, reason)
}

// ---------------------------------------------------------------- the courier's steps

// RegisterCourier creates the courier profile of a user; an admin approves it before it can take deliveries.
func (s *Service) RegisterCourier(ctx context.Context, userID, name, phone string, vehicle domain.VehicleType, zoneIDs []string, organizationID *string) (*domain.Courier, error) {
	// A courier who works for a delivery company is registered by someone who acts for that company.
	if organizationID != nil && !s.members.CanManage(ctx, *organizationID, userID) {
		return nil, domain.ErrInsufficientPermissions
	}
	for _, id := range zoneIDs {
		z, err := s.repo.FindZone(ctx, id)
		if err != nil || z.OrganizationID != nil {
			return nil, fmt.Errorf("%w: unknown zone", domain.ErrInvalidDelivery)
		}
	}
	c, err := domain.NewCourier(userID, name, phone, vehicle, zoneIDs, s.now())
	if err != nil {
		return nil, err
	}
	c.OrganizationID = organizationID
	if err := s.repo.CreateCourier(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// ProviderCouriers lists the couriers of a delivery company to the people who act for it.
func (s *Service) ProviderCouriers(ctx context.Context, actorID, organizationID string) ([]*domain.Courier, error) {
	if !s.members.CanManage(ctx, organizationID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.ListCouriersOfOrganization(ctx, organizationID)
}

// MyCourier returns the courier profile of a user.
func (s *Service) MyCourier(ctx context.Context, userID string) (*domain.Courier, error) {
	return s.repo.FindCourierByUser(ctx, userID)
}

// SetOnline opens or closes a courier's availability. An unapproved courier cannot go online.
func (s *Service) SetOnline(ctx context.Context, userID string, online bool) (*domain.Courier, error) {
	c, err := s.repo.FindCourierByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if online && !c.Approved {
		return nil, domain.ErrCourierNotApproved
	}
	c.Online = online
	return c, s.repo.UpdateCourier(ctx, c)
}

// UpdateCourierZones changes the zones a courier serves.
func (s *Service) UpdateCourierZones(ctx context.Context, userID string, zoneIDs []string) (*domain.Courier, error) {
	c, err := s.repo.FindCourierByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(zoneIDs) == 0 {
		return nil, fmt.Errorf("%w: choose at least one zone", domain.ErrInvalidDelivery)
	}
	for _, id := range zoneIDs {
		z, err := s.repo.FindZone(ctx, id)
		if err != nil || z.OrganizationID != nil {
			return nil, fmt.Errorf("%w: unknown zone", domain.ErrInvalidDelivery)
		}
	}
	c.ZoneIDs = append([]string{}, zoneIDs...)
	return c, s.repo.UpdateCourier(ctx, c)
}

func (s *Service) activeCourier(ctx context.Context, userID string) (*domain.Courier, error) {
	c, err := s.repo.FindCourierByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !c.Approved {
		return nil, domain.ErrCourierNotApproved
	}
	return c, nil
}

// BoardItem is what a courier sees before taking a delivery: no address, no names.
type BoardItem struct {
	ID           string
	ZoneName     string
	FeeMinor     int64
	PayoutMinor  int64
	Currency     string
	WaitingSince time.Time
}

// Board lists what is waiting for a courier in the zones they serve. Offline couriers see nothing.
func (s *Service) Board(ctx context.Context, userID string) ([]BoardItem, error) {
	c, err := s.activeCourier(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !c.Online {
		return nil, nil
	}
	list, err := s.repo.Board(ctx, c.ZoneIDs, 50)
	if err != nil {
		return nil, err
	}
	out := make([]BoardItem, 0, len(list))
	for _, d := range list {
		out = append(out, BoardItem{ID: d.ID, ZoneName: d.ZoneName, FeeMinor: d.FeeMinor, PayoutMinor: domain.CourierPayoutFor(d.FeeMinor, s.commission), Currency: d.Currency, WaitingSince: d.UpdatedAt})
	}
	return out, nil
}

// Claim takes a delivery from the board. The first courier wins.
func (s *Service) Claim(ctx context.Context, userID, deliveryID string) (*domain.Delivery, error) {
	c, err := s.activeCourier(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !c.Online {
		return nil, fmt.Errorf("%w: go online first", domain.ErrInvalidDelivery)
	}
	d, err := s.repo.FindDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	if !c.Serves(d.ZoneID) {
		return nil, domain.ErrCourierNotServingZone
	}
	ok, err := s.repo.Claim(ctx, d.ID, c.ID, domain.CourierPayoutFor(d.FeeMinor, s.commission), domain.MaxCourierOpen, s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrDeliveryTaken
	}
	s.event(ctx, d, string(domain.ParcelAssigned), userID, c.Name)
	return s.repo.FindDelivery(ctx, d.ID)
}

func (s *Service) mine(ctx context.Context, userID, deliveryID string) (*domain.Courier, *domain.Delivery, error) {
	c, err := s.activeCourier(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	d, err := s.repo.FindDelivery(ctx, deliveryID)
	if err != nil {
		return nil, nil, err
	}
	if d.CourierID == nil || *d.CourierID != c.ID {
		return nil, nil, domain.ErrDeliveryNotFound
	}
	return c, d, nil
}

// Release gives a delivery back before pick-up; it returns to the board.
func (s *Service) Release(ctx context.Context, userID, deliveryID string) (*domain.Delivery, error) {
	c, d, err := s.mine(ctx, userID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Status != domain.ParcelAssigned {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelSeekingCourier, domain.DeliveryChange{ClearCourier: true}, userID, c.Name)
}

// PickUp: the courier has the goods and sets out.
func (s *Service) PickUp(ctx context.Context, userID, deliveryID string) (*domain.Delivery, error) {
	c, d, err := s.mine(ctx, userID, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.Status != domain.ParcelAssigned {
		return nil, domain.ErrInvalidDeliveryStep
	}
	return s.step(ctx, d, domain.ParcelInTransit, domain.DeliveryChange{}, userID, c.Name)
}

// Confirm: the courier hands over the goods and types the buyer's code.
func (s *Service) Confirm(ctx context.Context, userID, deliveryID, code string) (*domain.Delivery, error) {
	_, d, err := s.mine(ctx, userID, deliveryID)
	if err != nil {
		return nil, err
	}
	return s.handover(ctx, d, userID, code)
}

// Missed: the courier could not hand the goods over.
func (s *Service) Missed(ctx context.Context, userID, deliveryID, reason string) (*domain.Delivery, error) {
	_, d, err := s.mine(ctx, userID, deliveryID)
	if err != nil {
		return nil, err
	}
	return s.fail(ctx, d, userID, reason)
}

// MyDeliveries lists a courier's deliveries.
func (s *Service) MyDeliveries(ctx context.Context, userID string, activeOnly bool) ([]*domain.Delivery, error) {
	c, err := s.repo.FindCourierByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListForCourier(ctx, c.ID, activeOnly, 100)
}

// ---------------------------------------------------------------- live positions

// Live is what one person sees of the other side of a delivery on the map.
type Live struct {
	DeliveryID string
	Status     domain.DeliveryStatus
	// Other is the other side's last position (nil until it shared one); Mine is the caller's own.
	Other *domain.DeliveryPosition
	Mine  *domain.DeliveryPosition
	// You is the caller's side: PartyBuyer or PartyCourier.
	You     string
	Address string // where the goods go, for the carrier
	Stale   bool   // the other side's position is old
	// OtherName and OtherPhone say who the other side is, to call them.
	OtherName, OtherPhone string
}

// ---- tracking links: the same map without signing in, for people who only have WhatsApp. A link belongs to one
// side of one delivery and stops working when the delivery is over.

// TrackToken makes the link token of one side of a delivery.
func (s *Service) TrackToken(deliveryID, party string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("delivery-track:" + deliveryID + ":" + party))
	return deliveryID + "." + party[:1] + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:12])
}

func (s *Service) resolveTrack(ctx context.Context, token string) (*domain.Delivery, string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, "", domain.ErrDeliveryNotFound
	}
	party := map[string]string{"b": domain.PartyBuyer, "c": domain.PartyCourier}[parts[1]]
	if party == "" || !hmac.Equal([]byte(s.TrackToken(parts[0], party)), []byte(token)) {
		return nil, "", domain.ErrDeliveryNotFound
	}
	d, err := s.repo.FindDelivery(ctx, parts[0])
	if err != nil {
		return nil, "", err
	}
	if d.Status.IsFinal() {
		return nil, "", domain.ErrDeliveryNotFound
	}
	return d, party, nil
}

// LiveByToken is LiveFor for a tracking link.
func (s *Service) LiveByToken(ctx context.Context, token string) (*Live, error) {
	d, party, err := s.resolveTrack(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.live(ctx, d, party)
}

// ReportByToken is ReportPosition for a tracking link.
func (s *Service) ReportByToken(ctx context.Context, token string, lat, lng float64, accuracyM int) error {
	d, party, err := s.resolveTrack(ctx, token)
	if err != nil {
		return err
	}
	return s.report(ctx, d, party, lat, lng, accuracyM)
}

// partyOf says on which side of an active delivery a person stands, or ErrDeliveryNotFound.
func (s *Service) partyOf(ctx context.Context, userID string, d *domain.Delivery) (string, error) {
	if d.BuyerID == userID {
		return domain.PartyBuyer, nil
	}
	if d.CourierID != nil {
		if c, err := s.repo.FindCourierByUser(ctx, userID); err == nil && c.ID == *d.CourierID {
			return domain.PartyCourier, nil
		}
	}
	if d.Carrier == domain.CarrierSeller && s.members.CanManage(ctx, d.OrganizationID, userID) {
		return domain.PartyCourier, nil
	}
	return "", domain.ErrDeliveryNotFound
}

func (s *Service) liveStatus(d *domain.Delivery) bool {
	return d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit
}

// ReportPosition records where someone is, while the delivery is on its way. Only the buyer and the carrier can.
func (s *Service) ReportPosition(ctx context.Context, userID, deliveryID string, lat, lng float64, accuracyM int) error {
	d, err := s.repo.FindDelivery(ctx, deliveryID)
	if err != nil {
		return err
	}
	party, err := s.partyOf(ctx, userID, d)
	if err != nil {
		return err
	}
	return s.report(ctx, d, party, lat, lng, accuracyM)
}

func (s *Service) report(ctx context.Context, d *domain.Delivery, party string, lat, lng float64, accuracyM int) error {
	if !s.liveStatus(d) {
		return domain.ErrInvalidDeliveryStep
	}
	if err := (domain.GeoPoint{Latitude: lat, Longitude: lng}).Validate(); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalidDelivery, err)
	}
	if accuracyM < 0 || accuracyM > 100000 {
		accuracyM = 0
	}
	return s.repo.SavePosition(ctx, domain.DeliveryPosition{DeliveryID: d.ID, Party: party, Latitude: lat, Longitude: lng, AccuracyM: accuracyM, At: s.now()})
}

// LiveFor returns the other side's position to the buyer and to the carrier of an active delivery. Anyone else, and
// anyone once the delivery is over, gets nothing.
func (s *Service) LiveFor(ctx context.Context, userID, deliveryID string) (*Live, error) {
	d, err := s.repo.FindDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	party, err := s.partyOf(ctx, userID, d)
	if err != nil {
		return nil, err
	}
	return s.live(ctx, d, party)
}

func (s *Service) live(ctx context.Context, d *domain.Delivery, party string) (*Live, error) {
	live := &Live{DeliveryID: d.ID, Status: d.Status, You: party}
	if party == domain.PartyCourier {
		live.Address = d.Address
	}
	// The name and number of the other side, to call them: the buyer gets the carrier's, the carrier the receiver's.
	if party == domain.PartyBuyer {
		live.OtherName, live.OtherPhone = d.CarrierName, d.CarrierPhone
		if d.CourierID != nil {
			if c, err := s.repo.FindCourier(ctx, *d.CourierID); err == nil {
				live.OtherName, live.OtherPhone = c.Name, c.Phone
			}
		}
	} else {
		live.OtherName, live.OtherPhone = d.ReceiverName, d.ReceiverPhone
	}
	if !s.liveStatus(d) {
		return live, nil
	}
	all, err := s.repo.Positions(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		p := all[i]
		if p.Party == party {
			live.Mine = &p
		} else {
			live.Other = &p
			live.Stale = s.now().Sub(p.At) > domain.PositionStaleAfter
		}
	}
	return live, nil
}

// ---------------------------------------------------------------- shared steps

func (s *Service) handover(ctx context.Context, d *domain.Delivery, actorID, code string) (*domain.Delivery, error) {
	if d.Status != domain.ParcelInTransit {
		return nil, domain.ErrInvalidDeliveryStep
	}
	if err := d.CheckHandover(s.secret, code); err != nil {
		if errors.Is(err, domain.ErrHandoverCodeWrong) {
			// The count is kept in SQL so two guesses at once cannot both be free.
			if n, cerr := s.repo.NoteHandoverAttempt(ctx, d.ID); cerr == nil && n >= domain.MaxHandoverAttempts {
				return nil, domain.ErrHandoverLocked
			}
		}
		return nil, err
	}
	out, err := s.step(ctx, d, domain.ParcelDelivered, domain.DeliveryChange{}, actorID, "")
	if err != nil {
		return nil, err
	}
	if ferr := s.orders.Delivered(ctx, d.OrderID); ferr != nil {
		// The goods are handed over, which is what matters; the seller can still close the order by hand.
		s.event(ctx, d, "note", "system", "la commande n’a pas pu être clôturée automatiquement")
	}
	return out, nil
}

func (s *Service) fail(ctx context.Context, d *domain.Delivery, actorID, reason string) (*domain.Delivery, error) {
	if d.Status != domain.ParcelInTransit {
		return nil, domain.ErrInvalidDeliveryStep
	}
	reason = clip(strings.TrimSpace(reason), domain.MaxDeliveryNoteLen)
	if reason == "" {
		return nil, fmt.Errorf("%w: say why", domain.ErrInvalidDelivery)
	}
	return s.step(ctx, d, domain.ParcelFailed, domain.DeliveryChange{FailureReason: &reason}, actorID, reason)
}

// step moves a delivery and records it. A false move means someone else got there first.
func (s *Service) step(ctx context.Context, d *domain.Delivery, to domain.DeliveryStatus, set domain.DeliveryChange, actorID, note string) (*domain.Delivery, error) {
	if !d.Status.CanMoveTo(to) {
		return nil, domain.ErrInvalidDeliveryStep
	}
	ok, err := s.repo.Move(ctx, d.ID, d.Status, to, set, s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrInvalidDeliveryStep
	}
	if to == domain.ParcelDelivered || to == domain.ParcelFailed || to == domain.ParcelCancelled || to == domain.ParcelReady || to == domain.ParcelSeekingCourier {
		_ = s.repo.ClearPositions(ctx, d.ID) // nobody keeps a trace of where they went
	}
	s.event(ctx, d, string(to), actorID, note)
	return s.repo.FindDelivery(ctx, d.ID)
}

func (s *Service) event(ctx context.Context, d *domain.Delivery, kind, actorID, note string) {
	// The timeline is a convenience: a failure to write it never undoes a step.
	_ = s.repo.AddEvent(ctx, &domain.DeliveryEvent{ID: domain.NewID(), DeliveryID: d.ID, Kind: kind, ActorID: actorID, Note: clip(note, domain.MaxDeliveryNoteLen), CreatedAt: s.now()})
}

func clip(v string, n int) string {
	if len(v) > n {
		return v[:n]
	}
	return v
}

// ---------------------------------------------------------------- settings, zones and couriers (seller and admin)

// SettingsFor returns a seller's delivery choices to a member.
func (s *Service) SettingsFor(ctx context.Context, actorID, orgID string) (domain.DeliverySettings, error) {
	if !s.members.CanManage(ctx, orgID, actorID) {
		return domain.DeliverySettings{}, domain.ErrInsufficientPermissions
	}
	return s.repo.GetSettings(ctx, orgID)
}

// SaveSettings changes a seller's delivery choices.
func (s *Service) SaveSettings(ctx context.Context, actorID string, set domain.DeliverySettings) error {
	if !s.members.CanManage(ctx, set.OrganizationID, actorID) {
		return domain.ErrInsufficientPermissions
	}
	return s.repo.SaveSettings(ctx, set)
}

// ZonesOf lists the zones a seller defined itself (all of them, active or not).
func (s *Service) ZonesOf(ctx context.Context, actorID, orgID string) ([]*domain.DeliveryZone, error) {
	if !s.members.CanManage(ctx, orgID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.ListZones(ctx, &orgID)
}

// SaveZone creates or changes a zone: a seller's own (orgID set) or a platform zone (staff only, orgID nil).
func (s *Service) SaveZone(ctx context.Context, actorID string, orgID *string, zoneID, name string, feeMinor int64, currency string, active bool, sort int) (*domain.DeliveryZone, error) {
	if orgID == nil {
		if !s.members.IsStaff(ctx, actorID) {
			return nil, domain.ErrInsufficientPermissions
		}
	} else if !s.members.CanManage(ctx, *orgID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	if zoneID == "" {
		z, err := domain.NewDeliveryZone(orgID, name, feeMinor, currency, sort, s.now())
		if err != nil {
			return nil, err
		}
		z.Active = active
		return z, s.repo.CreateZone(ctx, z)
	}
	z, err := s.repo.FindZone(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if (z.OrganizationID == nil) != (orgID == nil) || (z.OrganizationID != nil && *z.OrganizationID != *orgID) {
		return nil, domain.ErrDeliveryZoneNotFound
	}
	nz, err := domain.NewDeliveryZone(orgID, name, feeMinor, currency, sort, z.CreatedAt)
	if err != nil {
		return nil, err
	}
	z.Name, z.FeeMinor, z.Currency, z.Active, z.Sort = nz.Name, nz.FeeMinor, nz.Currency, active, sort
	return z, s.repo.UpdateZone(ctx, z)
}

// PlatformZones lists the zones every seller without its own can use.
func (s *Service) PlatformZones(ctx context.Context) ([]*domain.DeliveryZone, error) {
	return s.repo.ListZones(ctx, nil)
}

// Couriers lists courier profiles for staff, optionally only the approved or the waiting ones.
func (s *Service) Couriers(ctx context.Context, actorID string, approved *bool) ([]*domain.Courier, error) {
	if !s.members.IsStaff(ctx, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.ListCouriers(ctx, approved)
}

// ApproveCourier lets staff accept or suspend a courier. A suspended courier goes offline.
func (s *Service) ApproveCourier(ctx context.Context, actorID, courierID string, approved bool) (*domain.Courier, error) {
	if !s.members.IsStaff(ctx, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	c, err := s.repo.FindCourier(ctx, courierID)
	if err != nil {
		return nil, err
	}
	c.Approved = approved
	if !approved {
		c.Online = false
	}
	return c, s.repo.UpdateCourier(ctx, c)
}
