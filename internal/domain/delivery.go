package domain

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DeliveryStatus is where a delivery stands. See docs/architecture/DELIVERY_ENGINE.md.
type DeliveryStatus string

const (
	ParcelPlaced         DeliveryStatus = "PLACED"          // created with the order
	ParcelPreparing      DeliveryStatus = "PREPARING"       // the seller is packing
	ParcelReady          DeliveryStatus = "READY"           // packed, nobody carries it yet
	ParcelSeekingCourier DeliveryStatus = "SEEKING_COURIER" // on the courier board
	ParcelAssigned       DeliveryStatus = "ASSIGNED"        // a courier took it
	ParcelInTransit      DeliveryStatus = "IN_TRANSIT"      // on its way to the buyer
	ParcelDelivered      DeliveryStatus = "DELIVERED"       // handed over with the buyer's code
	ParcelFailed         DeliveryStatus = "FAILED"          // could not be handed over
	ParcelCancelled      DeliveryStatus = "CANCELLED"
)

// Carrier says who carries a delivery.
type Carrier string

const (
	CarrierSeller  Carrier = "SELLER"
	CarrierCourier Carrier = "COURIER"
)

// Delivery limits.
const (
	MaxHandoverAttempts   = 5
	MaxCourierOpen        = 3 // deliveries a courier may hold at once
	MaxDeliveryAddressLen = 300
	MaxDeliveryNoteLen    = 300
	DeliveryLinePrefix    = "delivery:" // the order line that carries the fee
	DefaultCommissionBps  = 1000
)

var (
	ErrDeliveryNotFound        = errors.New("delivery not found")
	ErrDeliveryZoneNotFound    = errors.New("delivery zone not found")
	ErrDeliveryNotOffered      = errors.New("this seller does not deliver there")
	ErrInvalidDelivery         = errors.New("invalid delivery")
	ErrInvalidDeliveryStep     = errors.New("this delivery cannot move to that step")
	ErrDeliveryTaken           = errors.New("this delivery was already taken")
	ErrCourierNotFound         = errors.New("courier not found")
	ErrCourierNotApproved      = errors.New("the courier is not approved yet")
	ErrCourierBusy             = errors.New("the courier already holds the maximum number of deliveries")
	ErrCourierNotServingZone   = errors.New("the courier does not serve this zone")
	ErrHandoverCodeWrong       = errors.New("wrong handover code")
	ErrHandoverLocked          = errors.New("too many wrong handover codes")
	ErrDeliveryAlreadyExists   = errors.New("this order already has a delivery")
	ErrDeliveryNotYours        = errors.New("this delivery is not yours")
	ErrDeliveryOrderNotPayable = errors.New("the order is not paid yet")
)

// IsDeliveryLine reports whether an order line is the delivery fee rather than a listing.
func IsDeliveryLine(listingID string) bool { return strings.HasPrefix(listingID, DeliveryLinePrefix) }

// DeliveryZone is an area with a delivery fee. OrganizationID nil means a platform zone.
type DeliveryZone struct {
	ID             string
	OrganizationID *string
	Name           string
	FeeMinor       int64
	Currency       string
	Active         bool
	Sort           int
	CreatedAt      time.Time
}

// NewDeliveryZone validates and creates a zone.
func NewDeliveryZone(orgID *string, name string, feeMinor int64, currency string, sort int, now time.Time) (*DeliveryZone, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return nil, fmt.Errorf("%w: a zone needs a name of at most 80 characters", ErrInvalidDelivery)
	}
	if feeMinor < 0 || len(currency) != 3 {
		return nil, fmt.Errorf("%w: invalid fee or currency", ErrInvalidDelivery)
	}
	return &DeliveryZone{ID: NewID(), OrganizationID: orgID, Name: name, FeeMinor: feeMinor, Currency: strings.ToUpper(currency), Active: true, Sort: sort, CreatedAt: now}, nil
}

// DeliverySettings are a seller's delivery choices. The zero value means "not set": use the defaults.
type DeliverySettings struct {
	OrganizationID string
	Offers         bool // the seller delivers at all
	SelfDelivery   bool // the seller can carry the goods itself
	CourierAllowed bool // Trezutil couriers may take its deliveries
}

// DefaultDeliverySettings is what a seller has until it changes something.
func DefaultDeliverySettings(orgID string) DeliverySettings {
	return DeliverySettings{OrganizationID: orgID, Offers: true, SelfDelivery: true, CourierAllowed: true}
}

// Courier is a person who delivers for Trezutil.
type Courier struct {
	ID             string
	UserID         string
	Name           string
	Phone          string
	Vehicle        VehicleType
	ZoneIDs        []string
	Online         bool
	Approved       bool
	DeliveriesDone int
	// OrganizationID is the delivery company (a supplier that provides delivery) the courier works for; nil for an
	// independent courier.
	OrganizationID *string
	CreatedAt      time.Time
}

// NewCourier validates and creates a courier profile (not approved yet).
func NewCourier(userID, name, phone string, vehicle VehicleType, zoneIDs []string, now time.Time) (*Courier, error) {
	name = strings.TrimSpace(name)
	phone = strings.TrimSpace(phone)
	if userID == "" || name == "" || len(name) > 80 || phone == "" || len(phone) > 32 {
		return nil, fmt.Errorf("%w: a courier needs a name and a phone", ErrInvalidDelivery)
	}
	switch vehicle {
	case VehicleBicycle, VehicleMotorbike, VehicleCar:
	default:
		return nil, fmt.Errorf("%w: unknown vehicle", ErrInvalidDelivery)
	}
	if len(zoneIDs) == 0 {
		return nil, fmt.Errorf("%w: choose at least one zone", ErrInvalidDelivery)
	}
	return &Courier{ID: NewID(), UserID: userID, Name: name, Phone: phone, Vehicle: vehicle, ZoneIDs: append([]string{}, zoneIDs...), CreatedAt: now}, nil
}

// Serves reports whether the courier covers a zone.
func (c *Courier) Serves(zoneID string) bool {
	for _, z := range c.ZoneIDs {
		if z == zoneID {
			return true
		}
	}
	return false
}

// Delivery is the physical hand-over of one order.
type Delivery struct {
	ID               string
	OrderID          string
	OrganizationID   string
	BuyerID          string
	Status           DeliveryStatus
	ZoneID           string
	ZoneName         string
	FeeMinor         int64
	Currency         string
	Address          string // a landmark address: street, number, what to look for
	ReceiverName     string
	ReceiverPhone    string
	Note             string
	Carrier          Carrier // empty until the seller chooses
	CarrierName      string  // who carries it when the seller does
	CarrierPhone     string
	CourierID        *string
	CourierPayout    int64 // frozen when a courier takes it
	HandoverAttempts int
	FailureReason    string
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// NewDeliveryInput is what placing a delivery needs.
type NewDeliveryInput struct {
	OrderID, OrganizationID, BuyerID           string
	Zone                                       *DeliveryZone
	Address, ReceiverName, ReceiverPhone, Note string
}

// NewDelivery validates and creates a delivery in PLACED.
func NewDelivery(in NewDeliveryInput, now time.Time) (*Delivery, error) {
	addr, name, phone, note := strings.TrimSpace(in.Address), strings.TrimSpace(in.ReceiverName), strings.TrimSpace(in.ReceiverPhone), strings.TrimSpace(in.Note)
	switch {
	case in.OrderID == "" || in.OrganizationID == "" || in.BuyerID == "" || in.Zone == nil:
		return nil, fmt.Errorf("%w: order, seller, buyer and zone are required", ErrInvalidDelivery)
	case len(addr) < 5 || len(addr) > MaxDeliveryAddressLen:
		return nil, fmt.Errorf("%w: write the address with a landmark (5 to %d characters)", ErrInvalidDelivery, MaxDeliveryAddressLen)
	case name == "" || len(name) > 80:
		return nil, fmt.Errorf("%w: who receives the goods?", ErrInvalidDelivery)
	case len(phone) < 6 || len(phone) > 32:
		return nil, fmt.Errorf("%w: a phone number to reach the receiver", ErrInvalidDelivery)
	case len(note) > MaxDeliveryNoteLen:
		return nil, fmt.Errorf("%w: the note is too long", ErrInvalidDelivery)
	}
	return &Delivery{ID: NewID(), OrderID: in.OrderID, OrganizationID: in.OrganizationID, BuyerID: in.BuyerID, Status: ParcelPlaced,
		ZoneID: in.Zone.ID, ZoneName: in.Zone.Name, FeeMinor: in.Zone.FeeMinor, Currency: in.Zone.Currency,
		Address: addr, ReceiverName: name, ReceiverPhone: phone, Note: note, Version: 1, CreatedAt: now, UpdatedAt: now}, nil
}

var deliveryTransitions = map[DeliveryStatus][]DeliveryStatus{
	ParcelPlaced:         {ParcelPreparing, ParcelCancelled},
	ParcelPreparing:      {ParcelReady, ParcelCancelled},
	ParcelReady:          {ParcelInTransit, ParcelSeekingCourier, ParcelCancelled},
	ParcelSeekingCourier: {ParcelAssigned, ParcelReady, ParcelCancelled},
	ParcelAssigned:       {ParcelInTransit, ParcelSeekingCourier, ParcelCancelled},
	ParcelInTransit:      {ParcelDelivered, ParcelFailed},
	ParcelFailed:         {ParcelReady, ParcelCancelled},
}

// CanMoveTo reports whether a step is allowed.
func (s DeliveryStatus) CanMoveTo(target DeliveryStatus) bool {
	for _, t := range deliveryTransitions[s] {
		if t == target {
			return true
		}
	}
	return false
}

// IsFinal reports a delivery that will not change again.
func (s DeliveryStatus) IsFinal() bool { return s == ParcelDelivered || s == ParcelCancelled }

// Label is the buyer-facing name of a status, in French.
func (s DeliveryStatus) Label() string {
	switch s {
	case ParcelPlaced:
		return "Commande reçue"
	case ParcelPreparing:
		return "En préparation"
	case ParcelReady:
		return "Prête à partir"
	case ParcelSeekingCourier:
		return "Recherche d’un livreur"
	case ParcelAssigned:
		return "Livreur trouvé"
	case ParcelInTransit:
		return "En route"
	case ParcelDelivered:
		return "Livrée"
	case ParcelFailed:
		return "Livraison manquée"
	case ParcelCancelled:
		return "Annulée"
	}
	return string(s)
}

// CourierPayoutFor is what a courier earns on a fee after the platform's commission (basis points).
func CourierPayoutFor(feeMinor int64, commissionBps int) int64 {
	if commissionBps < 0 || commissionBps > 10000 {
		commissionBps = DefaultCommissionBps
	}
	return feeMinor - feeMinor*int64(commissionBps)/10000
}

// HandoverCode derives the four-digit code of a delivery. It is never stored: whoever knows the secret can recompute it.
func HandoverCode(secret []byte, deliveryID string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("delivery-handover:" + deliveryID))
	sum := mac.Sum(nil)
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(sum[:4])%10000)
}

// CheckHandover compares a code with the delivery's, counting the failure. The caller persists the attempt count.
func (d *Delivery) CheckHandover(secret []byte, code string) error {
	if d.HandoverAttempts >= MaxHandoverAttempts {
		return ErrHandoverLocked
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(HandoverCode(secret, d.ID))) != 1 {
		d.HandoverAttempts++
		return ErrHandoverCodeWrong
	}
	return nil
}

// DeliveryEvent is one line of a delivery's timeline.
type DeliveryEvent struct {
	ID         string
	DeliveryID string
	Kind       string // a DeliveryStatus, or "note"
	ActorID    string
	Note       string
	CreatedAt  time.Time
}

// DeliveryRepository stores deliveries, zones, settings and couriers.
type DeliveryRepository interface {
	// Zones
	CreateZone(ctx context.Context, z *DeliveryZone) error
	UpdateZone(ctx context.Context, z *DeliveryZone) error
	FindZone(ctx context.Context, id string) (*DeliveryZone, error)
	// ZonesFor returns the active zones of a seller, or the platform zones when it has none of its own.
	ZonesFor(ctx context.Context, orgID string) ([]*DeliveryZone, error)
	ListZones(ctx context.Context, orgID *string) ([]*DeliveryZone, error)

	GetSettings(ctx context.Context, orgID string) (DeliverySettings, error)
	SaveSettings(ctx context.Context, s DeliverySettings) error

	CreateCourier(ctx context.Context, c *Courier) error
	FindCourier(ctx context.Context, id string) (*Courier, error)
	FindCourierByUser(ctx context.Context, userID string) (*Courier, error)
	UpdateCourier(ctx context.Context, c *Courier) error
	ListCouriers(ctx context.Context, approved *bool) ([]*Courier, error)
	ListCouriersOfOrganization(ctx context.Context, orgID string) ([]*Courier, error)

	CreateDelivery(ctx context.Context, d *Delivery) error
	// DeleteUnpaid removes a delivery still in PLACED (an order that did not take it).
	DeleteUnpaid(ctx context.Context, id string) error
	FindDelivery(ctx context.Context, id string) (*Delivery, error)
	FindDeliveryByOrder(ctx context.Context, orderID string) (*Delivery, error)
	ListForOrganization(ctx context.Context, orgID string, statuses []DeliveryStatus, limit int) ([]*Delivery, error)
	ListForBuyer(ctx context.Context, buyerID string, limit int) ([]*Delivery, error)
	// Board lists the deliveries waiting for a courier in the given zones.
	Board(ctx context.Context, zoneIDs []string, limit int) ([]*Delivery, error)
	ListForCourier(ctx context.Context, courierID string, activeOnly bool, limit int) ([]*Delivery, error)
	// Move changes the status when the delivery still has the expected one; false means someone else moved it first.
	Move(ctx context.Context, id string, from, to DeliveryStatus, set DeliveryChange, now time.Time) (bool, error)
	// Claim gives a delivery on the board to a courier, unless it was taken or the courier is full.
	Claim(ctx context.Context, id, courierID string, payoutMinor int64, maxOpen int, now time.Time) (bool, error)
	// NoteHandoverAttempt counts a wrong code and returns the attempts so far.
	NoteHandoverAttempt(ctx context.Context, id string) (int, error)
	// WhatsApp notices: deliveries whose status the buyer was not told yet, requests couriers were not alerted of,
	// and the couriers to alert.
	PendingBuyerNotices(ctx context.Context, limit int) ([]*Delivery, error)
	MarkBuyerNotified(ctx context.Context, id string, status DeliveryStatus) error
	PendingBoardAlerts(ctx context.Context, limit int) ([]*Delivery, error)
	MarkBoardAlerted(ctx context.Context, id string) error
	OnlineCouriersFor(ctx context.Context, zoneID string, limit int) ([]*Courier, error)
	// ActiveForBuyer returns the buyer's latest delivery that is not over.
	ActiveForBuyer(ctx context.Context, buyerID string) (*Delivery, error)
	// SavePosition replaces the last position of one side; Positions returns both; ClearPositions forgets them.
	SavePosition(ctx context.Context, p DeliveryPosition) error
	Positions(ctx context.Context, deliveryID string) ([]DeliveryPosition, error)
	ClearPositions(ctx context.Context, deliveryID string) error
	AddEvent(ctx context.Context, e *DeliveryEvent) error
	Events(ctx context.Context, deliveryID string) ([]*DeliveryEvent, error)
}

// Parties of a live delivery, for positions.
const (
	PartyCourier = "courier" // whoever carries the goods: a courier, or the seller's own carrier
	PartyBuyer   = "buyer"
)

// PositionStaleAfter is how old a position may be before it is shown as out of date.
const PositionStaleAfter = 2 * time.Minute

// DeliveryPosition is the last known place of one side of a delivery.
type DeliveryPosition struct {
	DeliveryID string
	Party      string
	Latitude   float64
	Longitude  float64
	AccuracyM  int
	At         time.Time
}

// DeliveryChange carries what a step changes besides the status.
type DeliveryChange struct {
	Carrier       Carrier
	CarrierName   *string
	CarrierPhone  *string
	ClearCourier  bool
	FailureReason *string
}
