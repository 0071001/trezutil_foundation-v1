package food

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Ordering food: a quote priced from the menu, the order (with the delivery fee as one of its lines), then the
// restaurant's answer. The customer sends ids and quantities only; every price is computed here.

// Cart limits.
const (
	MaxCartLines    = 30
	MaxLineQuantity = 20
)

// Defaults of the waiting times.
const (
	DefaultAcceptWindow = 5 * time.Minute
	DefaultPaymentLimit = 30 * time.Minute
)

// CartLine is one dish as the customer chose it.
type CartLine struct {
	ListingID string                `json:"listing_id"`
	Quantity  int                   `json:"quantity"`
	Choices   []domain.OptionChoice `json:"choices"`
	Note      string                `json:"note"`
}

// Cart is what the customer wants to order.
type Cart struct {
	StoreID string     `json:"store_id"`
	Mode    string     `json:"mode"` // delivery or pickup
	ZoneID  string     `json:"zone_id"`
	Lines   []CartLine `json:"lines"`
}

// QuoteLine is a cart line priced.
type QuoteLine struct {
	ListingID string
	Title     string
	Quantity  int
	UnitMinor int64
	LineMinor int64
	Options   []domain.ChosenOption
	Note      string
}

// Quote is the cart priced, ready to confirm. Nothing is created by asking for one.
type Quote struct {
	Restaurant    domain.Restaurant
	Mode          string
	Lines         []QuoteLine
	SubtotalMinor int64
	FeeMinor      int64
	TotalMinor    int64
	Currency      string
	PrepMinutes   int
	Zone          *domain.DeliveryZone
	Zones         []*domain.DeliveryZone // where the restaurant delivers
}

// Summary is the order in one line.
func (q *Quote) Summary() string {
	parts := make([]string, 0, len(q.Lines))
	for _, l := range q.Lines {
		text := fmt.Sprintf("%d x %s", l.Quantity, l.Title)
		var names []string
		for _, o := range l.Options {
			names = append(names, o.Name)
		}
		if len(names) > 0 {
			text += " (" + strings.Join(names, ", ") + ")"
		}
		if l.Note != "" {
			text += " [" + l.Note + "]"
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " ; ")
}

// Orders is what food ordering needs of the order core.
type Orders interface {
	CreatePricedOrder(ctx context.Context, customerID, organizationID, sellerID, storeID, currency string, items []*domain.OrderItem, idempotencyKey string) (*domain.Order, error)
	Order(ctx context.Context, orderID string) (*domain.Order, error)
	CancelUnpaid(ctx context.Context, orderID string) error
	// Fulfil marks a paid order handed to the customer.
	Fulfil(ctx context.Context, orderID, actorID string) error
}

// Deliveries is what food ordering needs of the delivery engine.
type Deliveries interface {
	Zones(ctx context.Context, organizationID string) ([]*domain.DeliveryZone, error)
	Attach(ctx context.Context, buyerID, orderID string, address, receiverName, receiverPhone, zoneID, note string) (*domain.Order, error)
	Prepare(ctx context.Context, actorID, orderID string) error
	Ready(ctx context.Context, actorID, orderID string) error
	CancelForOrder(ctx context.Context, orderID, reason string) error
	Status(ctx context.Context, orderID string) (domain.DeliveryStatus, error)
}

// Listings finds the seller of a dish.
type Listings interface {
	FindByID(ctx context.Context, id string) (*domain.Listing, error)
}

// Ordering is the food order service.
type Ordering struct {
	*Service
	food         domain.FoodOrderRepository
	orders       Orders
	deliveries   Deliveries // nil: pickup only
	listings     Listings
	secret       []byte
	acceptWindow time.Duration
	paymentLimit time.Duration
	contacts     Contacts
}

// NewOrdering adds ordering to the restaurant service. secret derives the pickup codes (at least 16 bytes).
func NewOrdering(s *Service, repo domain.FoodOrderRepository, orders Orders, deliveries Deliveries, listings Listings, secret []byte, acceptWindow time.Duration) (*Ordering, error) {
	if len(secret) < 16 {
		return nil, errors.New("food: the code secret must be at least 16 bytes")
	}
	if acceptWindow <= 0 {
		acceptWindow = DefaultAcceptWindow
	}
	return &Ordering{Service: s, food: repo, orders: orders, deliveries: deliveries, listings: listings, secret: secret, acceptWindow: acceptWindow, paymentLimit: DefaultPaymentLimit}, nil
}

// PickupCode is the 4-digit code a customer shows to collect their bag. Derived, never stored.
func (o *Ordering) PickupCode(orderID string) string {
	mac := hmac.New(sha256.New, o.secret)
	mac.Write([]byte("pickup:" + orderID))
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(mac.Sum(nil))%10000)
}

func notOrderable(why string) error { return fmt.Errorf("%w: %s", domain.ErrFoodNotOrderable, why) }

// Quote prices a cart against the menu as it is now.
func (o *Ordering) Quote(ctx context.Context, cart Cart) (*Quote, error) {
	menu, err := o.Menu(ctx, cart.StoreID)
	if err != nil {
		return nil, err
	}
	switch menu.Card.State {
	case domain.PausedByRestaurant:
		return nil, notOrderable("the restaurant has paused orders")
	case domain.ClosedNow:
		return nil, notOrderable("the restaurant is closed")
	case domain.OrderableNow:
	default:
		return nil, notOrderable("the restaurant is not taking orders")
	}
	if len(cart.Lines) == 0 || len(cart.Lines) > MaxCartLines {
		return nil, notOrderable("the cart is empty or too long")
	}
	r := menu.Card.Restaurant
	dishes := map[string]domain.Dish{}
	for _, d := range menu.Dishes {
		dishes[d.ListingID] = d
	}
	q := &Quote{Restaurant: r, Mode: cart.Mode, Currency: r.Currency, PrepMinutes: r.PrepMinutes}
	for _, line := range cart.Lines {
		d, ok := dishes[line.ListingID]
		if !ok {
			return nil, domain.ErrDishNotFound
		}
		if !d.Orderable() {
			return nil, notOrderable(d.Title + " is sold out")
		}
		if d.Currency != r.Currency {
			return nil, notOrderable(d.Title + " is priced in another currency")
		}
		if line.Quantity < 1 || line.Quantity > MaxLineQuantity {
			return nil, notOrderable("a quantity is between 1 and 20")
		}
		note := strings.TrimSpace(line.Note)
		if len([]rune(note)) > 140 {
			return nil, notOrderable("a note is at most 140 characters")
		}
		unit, chosen, err := domain.PriceDish(d.PriceMinor, d.Groups, line.Choices)
		if err != nil {
			return nil, err
		}
		total := unit * int64(line.Quantity)
		q.Lines = append(q.Lines, QuoteLine{ListingID: d.ListingID, Title: d.Title, Quantity: line.Quantity, UnitMinor: unit, LineMinor: total, Options: chosen, Note: note})
		q.SubtotalMinor += total
		if d.PrepMinutes > q.PrepMinutes {
			q.PrepMinutes = d.PrepMinutes
		}
	}
	if !domain.MinimumOrderMet(q.SubtotalMinor, r.MinOrderMinor) {
		return nil, notOrderable(fmt.Sprintf("the minimum order is %d.%02d %s", r.MinOrderMinor/100, r.MinOrderMinor%100, r.Currency))
	}
	if o.deliveries != nil {
		zones, err := o.deliveries.Zones(ctx, r.OrganizationID)
		if err != nil {
			return nil, err
		}
		for _, z := range zones {
			if z.Currency == r.Currency {
				q.Zones = append(q.Zones, z)
			}
		}
	}
	switch cart.Mode {
	case domain.FoodPickup:
		if !r.PickupAllowed {
			return nil, notOrderable("this restaurant does not offer pickup")
		}
	case domain.FoodDelivery:
		if len(q.Zones) == 0 {
			return nil, notOrderable("this restaurant does not deliver yet")
		}
		if cart.ZoneID != "" {
			for _, z := range q.Zones {
				if z.ID == cart.ZoneID {
					q.Zone, q.FeeMinor = z, z.FeeMinor
				}
			}
			if q.Zone == nil {
				return nil, notOrderable("the restaurant does not deliver to that zone")
			}
		}
	default:
		return nil, notOrderable("choose delivery or pickup")
	}
	q.TotalMinor = q.SubtotalMinor + q.FeeMinor
	return q, nil
}

// Checkout is a cart with where it goes.
type Checkout struct {
	Cart
	Address        string `json:"address"`
	ReceiverName   string `json:"receiver_name"`
	ReceiverPhone  string `json:"receiver_phone"`
	Note           string `json:"note"`
	IdempotencyKey string `json:"-"`
}

// Place creates the order of a cart, priced again at this moment, waiting for its payment. A retry with the same key
// returns the same order.
func (o *Ordering) Place(ctx context.Context, customerID string, in Checkout) (*domain.FoodOrder, error) {
	if customerID == "" {
		return nil, domain.ErrInsufficientPermissions
	}
	q, err := o.Quote(ctx, in.Cart)
	if err != nil {
		return nil, err
	}
	if in.Mode == domain.FoodDelivery && (q.Zone == nil || strings.TrimSpace(in.Address) == "" || strings.TrimSpace(in.ReceiverPhone) == "") {
		return nil, notOrderable("a delivery needs a zone, an address and a phone number")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 300 {
		return nil, notOrderable("the note is at most 300 characters")
	}
	now := o.now()
	var sellerID string
	items := make([]*domain.OrderItem, 0, len(q.Lines))
	for _, l := range q.Lines {
		listing, err := o.listings.FindByID(ctx, l.ListingID)
		if err != nil || listing.StoreID != in.StoreID {
			return nil, domain.ErrDishNotFound
		}
		sellerID = listing.SellerID
		item := domain.NewOrderItem("", l.ListingID, l.Title, l.Quantity, domain.NewMoney(l.UnitMinor, q.Currency), now.Unix())
		item.Options, item.Note = l.Options, l.Note
		items = append(items, item)
	}
	order, err := o.orders.CreatePricedOrder(ctx, customerID, q.Restaurant.OrganizationID, sellerID, in.StoreID, q.Currency, items, in.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	if existing, err := o.food.Get(ctx, order.ID); err == nil {
		return existing, nil // the same checkout again
	}
	total := order.TotalAmount.AmountMinor
	if in.Mode == domain.FoodDelivery {
		priced, err := o.deliveries.Attach(ctx, customerID, order.ID, in.Address, in.ReceiverName, in.ReceiverPhone, in.ZoneID, note)
		if err != nil {
			_ = o.orders.CancelUnpaid(ctx, order.ID)
			return nil, err
		}
		total = priced.TotalAmount.AmountMinor
	}
	food := &domain.FoodOrder{OrderID: order.ID, StoreID: in.StoreID, OrganizationID: q.Restaurant.OrganizationID, CustomerID: customerID,
		RestaurantName: q.Restaurant.Name, Mode: in.Mode, Status: domain.FoodAwaitingPayment, Note: note, Summary: q.Summary(),
		TotalMinor: total, Currency: q.Currency, CreatedAt: now}
	if err := o.food.Create(ctx, food); err != nil {
		_ = o.orders.CancelUnpaid(ctx, order.ID)
		return nil, err
	}
	return food, nil
}

func paid(s domain.OrderStatus) bool {
	switch s {
	case domain.OrderStatusPaid, domain.OrderStatusConfirmed, domain.OrderStatusProcessing, domain.OrderStatusReadyForFulfillment,
		domain.OrderStatusFulfilled, domain.OrderStatusCompleted:
		return true
	}
	return false
}

// refresh moves an order on from what has happened elsewhere: its payment, or its delivery.
func (o *Ordering) refresh(ctx context.Context, f *domain.FoodOrder) *domain.FoodOrder {
	now := o.now()
	switch f.Status {
	case domain.FoodAwaitingPayment:
		order, err := o.orders.Order(ctx, f.OrderID)
		if err != nil {
			return f
		}
		next := *f
		switch {
		case paid(order.Status):
			deadline := domain.AcceptDeadline(now, o.acceptWindow)
			next.Status, next.PaidAt, next.AcceptDeadline = domain.FoodAwaitingAcceptance, &now, &deadline
		case order.Status == domain.OrderStatusCancelled || order.Status == domain.OrderStatusExpired || order.Status == domain.OrderStatusRefunded:
			next.Status, next.Reason = domain.FoodCancelled, "the order was cancelled"
		case now.Sub(f.CreatedAt) > o.paymentLimit:
			if err := o.orders.CancelUnpaid(ctx, f.OrderID); err != nil {
				return f
			}
			next.Status, next.Reason = domain.FoodCancelled, "not paid in time"
		default:
			return f
		}
		if o.food.Move(ctx, &next, f.Status) == nil {
			if next.Status == domain.FoodCancelled {
				o.dropDelivery(ctx, f.OrderID, next.Reason)
			}
			return &next
		}
	case domain.FoodAwaitingAcceptance:
		if f.AcceptDeadline != nil && now.After(*f.AcceptDeadline) {
			next := *f
			next.Status, next.Reason, next.RefundState = domain.FoodExpired, "the restaurant did not answer in time", domain.RefundRequested
			if o.food.Move(ctx, &next, f.Status) == nil {
				o.dropDelivery(ctx, f.OrderID, next.Reason)
				return &next
			}
		}
	case domain.FoodReady:
		if f.Mode == domain.FoodDelivery && o.deliveries != nil {
			if status, err := o.deliveries.Status(ctx, f.OrderID); err == nil && status == domain.ParcelDelivered {
				next := *f
				next.Status = domain.FoodCompleted
				if o.food.Move(ctx, &next, f.Status) == nil {
					return &next
				}
			}
		}
	}
	return f
}

func (o *Ordering) dropDelivery(ctx context.Context, orderID, reason string) {
	if o.deliveries != nil {
		_ = o.deliveries.CancelForOrder(ctx, orderID, reason)
	}
}

// Sweep advances every open order: payments seen, unanswered orders expired and marked for refund, deliveries done.
// It returns the orders whose state changed (for notices).
func (o *Ordering) Sweep(ctx context.Context) ([]domain.FoodOrder, error) {
	open, err := o.food.InStatus(ctx, []domain.FoodStatus{domain.FoodAwaitingPayment, domain.FoodAwaitingAcceptance, domain.FoodReady}, 500)
	if err != nil {
		return nil, err
	}
	var changed []domain.FoodOrder
	for i := range open {
		if next := o.refresh(ctx, &open[i]); next.Status != open[i].Status {
			changed = append(changed, *next)
		}
	}
	return changed, nil
}

// Get returns a food order to its customer or to the restaurant's team.
func (o *Ordering) Get(ctx context.Context, actorID, orderID string) (*domain.FoodOrder, error) {
	f, err := o.food.Get(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if f.CustomerID != actorID && !o.members.CanManage(ctx, f.OrganizationID, actorID) {
		return nil, domain.ErrFoodOrderNotFound // never confirm that someone else's order exists
	}
	return o.refresh(ctx, f), nil
}

// Mine lists a customer's food orders.
func (o *Ordering) MyOrders(ctx context.Context, customerID string) ([]domain.FoodOrder, error) {
	list, err := o.food.ForCustomer(ctx, customerID, 50)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i] = *o.refresh(ctx, &list[i])
	}
	return list, nil
}

// Board is the restaurant's orders: those to handle, then the recent ones. Unpaid orders are not shown.
func (o *Ordering) Board(ctx context.Context, actorID, storeID string) ([]domain.FoodOrder, error) {
	r, err := o.own(ctx, actorID, storeID)
	if err != nil {
		return nil, err
	}
	waiting, err := o.food.ForStore(ctx, r.StoreID, []domain.FoodStatus{domain.FoodAwaitingPayment}, 50)
	if err != nil {
		return nil, err
	}
	for i := range waiting {
		o.refresh(ctx, &waiting[i])
	}
	return o.food.ForStore(ctx, r.StoreID, []domain.FoodStatus{domain.FoodAwaitingAcceptance, domain.FoodPreparing, domain.FoodReady,
		domain.FoodCompleted, domain.FoodRejected, domain.FoodExpired}, 100)
}

// restaurantOrder loads an order the actor's restaurant may act on.
func (o *Ordering) restaurantOrder(ctx context.Context, actorID, orderID string) (*domain.FoodOrder, error) {
	f, err := o.food.Get(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if !o.members.CanManage(ctx, f.OrganizationID, actorID) {
		return nil, domain.ErrFoodOrderNotFound
	}
	return o.refresh(ctx, f), nil
}

// Accept takes the order and says in how many minutes it will be ready.
func (o *Ordering) Accept(ctx context.Context, actorID, orderID string, prepMinutes int) (*domain.FoodOrder, error) {
	f, err := o.restaurantOrder(ctx, actorID, orderID)
	if err != nil {
		return nil, err
	}
	if f.Status != domain.FoodAwaitingAcceptance {
		return nil, domain.ErrFoodWrongState
	}
	if prepMinutes < 1 || prepMinutes > 240 {
		return nil, notOrderable("the preparation time is between 1 and 240 minutes")
	}
	next := *f
	now := o.now()
	next.Status, next.PrepMinutes, next.AcceptedAt = domain.FoodPreparing, prepMinutes, &now
	if err := o.food.Move(ctx, &next, f.Status); err != nil {
		return nil, err
	}
	if f.Mode == domain.FoodDelivery && o.deliveries != nil {
		_ = o.deliveries.Prepare(ctx, actorID, orderID)
	}
	return &next, nil
}

// Reject refuses a paid order, with the reason the customer will read; the money goes back.
func (o *Ordering) Reject(ctx context.Context, actorID, orderID, reason string) (*domain.FoodOrder, error) {
	f, err := o.restaurantOrder(ctx, actorID, orderID)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if f.Status != domain.FoodAwaitingAcceptance {
		return nil, domain.ErrFoodWrongState
	}
	if reason == "" || len([]rune(reason)) > 300 {
		return nil, notOrderable("give the reason (at most 300 characters)")
	}
	next := *f
	next.Status, next.Reason, next.RefundState = domain.FoodRejected, reason, domain.RefundRequested
	if err := o.food.Move(ctx, &next, f.Status); err != nil {
		return nil, err
	}
	o.dropDelivery(ctx, orderID, reason)
	return &next, nil
}

// Ready says the bag is ready: a courier is asked for a delivery; for a pickup the customer is told to come.
func (o *Ordering) Ready(ctx context.Context, actorID, orderID string) (*domain.FoodOrder, error) {
	f, err := o.restaurantOrder(ctx, actorID, orderID)
	if err != nil {
		return nil, err
	}
	if f.Status != domain.FoodPreparing {
		return nil, domain.ErrFoodWrongState
	}
	next := *f
	now := o.now()
	next.Status, next.ReadyAt = domain.FoodReady, &now
	if err := o.food.Move(ctx, &next, f.Status); err != nil {
		return nil, err
	}
	if f.Mode == domain.FoodDelivery && o.deliveries != nil {
		_ = o.deliveries.Ready(ctx, actorID, orderID)
	}
	return &next, nil
}

// Handover closes a pickup: the customer shows their code. (A delivery closes with the delivery's own code.)
func (o *Ordering) Handover(ctx context.Context, actorID, orderID, code string) (*domain.FoodOrder, error) {
	f, err := o.restaurantOrder(ctx, actorID, orderID)
	if err != nil {
		return nil, err
	}
	if f.Status != domain.FoodReady || f.Mode != domain.FoodPickup {
		return nil, domain.ErrFoodWrongState
	}
	if !hmac.Equal([]byte(strings.TrimSpace(code)), []byte(o.PickupCode(orderID))) {
		return nil, domain.ErrWrongProofCode
	}
	if err := o.orders.Fulfil(ctx, orderID, actorID); err != nil {
		return nil, err
	}
	next := *f
	next.Status = domain.FoodCompleted
	if err := o.food.Move(ctx, &next, f.Status); err != nil {
		return nil, err
	}
	return &next, nil
}

// Cancel is the customer giving up, allowed until the restaurant accepts. A paid order is refunded.
func (o *Ordering) Cancel(ctx context.Context, customerID, orderID string) (*domain.FoodOrder, error) {
	f, err := o.food.Get(ctx, orderID)
	if err != nil || f.CustomerID != customerID {
		return nil, domain.ErrFoodOrderNotFound
	}
	f = o.refresh(ctx, f)
	next := *f
	next.Status, next.Reason = domain.FoodCancelled, "cancelled by the customer"
	switch f.Status {
	case domain.FoodAwaitingPayment:
		if err := o.orders.CancelUnpaid(ctx, orderID); err != nil {
			return nil, err
		}
	case domain.FoodAwaitingAcceptance:
		next.RefundState = domain.RefundRequested
	default:
		return nil, domain.ErrFoodWrongState
	}
	if err := o.food.Move(ctx, &next, f.Status); err != nil {
		return nil, err
	}
	o.dropDelivery(ctx, orderID, next.Reason)
	return &next, nil
}
