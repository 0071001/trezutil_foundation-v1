// Package sellerorders is the seller's side of a paid order: they are told on WhatsApp and answer there.
//
// Nothing here moves money. A refusal records that a refund is due; the payment service sends it. Silence refunds
// nothing: the seller is reminded once, and the order stays for a person to look at.
package sellerorders

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
)

// Orders is the order lifecycle (delivery.NewOrderFlow).
type Orders interface {
	Order(ctx context.Context, id string) (*domain.Order, error)
	Prepare(ctx context.Context, actorID, orderID string) error
	MarkReady(ctx context.Context, actorID, orderID string) error
	Delivered(ctx context.Context, orderID string) error
}

// Parcels is the delivery of an order, when it has one (food.NewDeliveries).
type Parcels interface {
	Prepare(ctx context.Context, actorID, orderID string) error
	Ready(ctx context.Context, actorID, orderID string) error
	CancelForOrder(ctx context.Context, orderID, reason string) error
}

// Members says who acts for a seller organization.
type Members interface {
	CanManage(ctx context.Context, organizationID, userID string) bool
}

// Options are the service's settings.
type Options struct {
	Secret      []byte        // derives the collection code
	RemindAfter time.Duration // an unanswered order is recalled once after this; 2 hours by default
	WebURL      string
	// Phone gives a person's number.
	Phone func(ctx context.Context, userID string) string
}

// seller is an open order with the member the actor's answers are carried out as.
type seller struct {
	order domain.SellerOrder
	as    string
}

// Service follows paid orders for their sellers.
type Service struct {
	repo    domain.SellerOrderRepository
	orders  Orders
	parcels Parcels
	members Members
	opts    Options
	now     func() time.Time
}

// maxAge: an order paid longer ago than this is not announced (a first start must not wake up old orders).
const maxAge = 24 * time.Hour

// New builds the service.
func New(repo domain.SellerOrderRepository, orders Orders, parcels Parcels, members Members, opts Options) (*Service, error) {
	if len(opts.Secret) < 16 {
		return nil, errors.New("a secret of at least 16 bytes is needed for collection codes")
	}
	if opts.RemindAfter <= 0 {
		opts.RemindAfter = 2 * time.Hour
	}
	return &Service{repo: repo, orders: orders, parcels: parcels, members: members, opts: opts, now: time.Now}, nil
}

// Ref is the short name of an order, typed back on WhatsApp.
func Ref(orderID string) string { return food.Ref(orderID) }

// PickupCode is the 4-digit code the buyer shows to collect. Derived, never stored.
func (s *Service) PickupCode(orderID string) string {
	mac := hmac.New(sha256.New, s.opts.Secret)
	mac.Write([]byte("seller-pickup:" + orderID))
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(mac.Sum(nil))%10000)
}

// Sweep takes up newly paid orders and follows what was done elsewhere. It returns how many are new.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	if err := s.repo.Reconcile(ctx); err != nil {
		return 0, err
	}
	ids, err := s.repo.NewlyPaid(ctx, s.now().Add(-maxAge), 100)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, id := range ids {
		o, err := s.orders.Order(ctx, id)
		if err != nil {
			return added, err
		}
		so := &domain.SellerOrder{
			OrderID: o.ID, OrganizationID: o.OrganizationID, StoreID: o.StoreID, BuyerID: o.CustomerID,
			Status: domain.SellerOrderNew, Currency: o.Currency, CreatedAt: s.now(),
		}
		var lines []string
		for _, it := range o.Items {
			if domain.IsDeliveryLine(it.ListingID) {
				so.HasDelivery = true
				continue
			}
			so.GoodsMinor += it.TotalPrice.AmountMinor
			lines = append(lines, fmt.Sprintf("%d × %s", it.Quantity, it.Title))
		}
		so.Summary = strings.Join(lines, ", ")
		if err := s.repo.Create(ctx, so); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// Find is the unfinished order with this reference among those the actor sells.
func (s *Service) Find(ctx context.Context, actorID, ref string) (*domain.SellerOrder, error) {
	o, _, err := s.find(ctx, actorID, ref)
	return o, err
}

func (s *Service) find(ctx context.Context, actorID, ref string) (*domain.SellerOrder, string, error) {
	list, err := s.mine(ctx, actorID)
	if err != nil {
		return nil, "", err
	}
	ref = strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(ref), "#"))
	for i := range list {
		if Ref(list[i].order.OrderID) == ref {
			return &list[i].order, list[i].as, nil
		}
	}
	return nil, "", domain.ErrSellerOrderNotFound
}

// Mine lists the unfinished orders the actor sells.
func (s *Service) Mine(ctx context.Context, actorID string) ([]domain.SellerOrder, error) {
	list, err := s.mine(ctx, actorID)
	var out []domain.SellerOrder
	for _, l := range list {
		out = append(out, l.order)
	}
	return out, err
}

// mine: a member who may manage the business answers as themself. The shop's own number may answer that shop's orders
// too, because the business declared it as such; its answers are carried out as a managing member.
func (s *Service) mine(ctx context.Context, actorID string) ([]seller, error) {
	open, err := s.repo.Open(ctx, 500)
	if err != nil {
		return nil, err
	}
	actor := ""
	if s.opts.Phone != nil {
		actor = Number(s.opts.Phone(ctx, actorID))
	}
	member := map[string]bool{}
	shop := map[string]string{} // store -> the member its number answers as, "" when the actor is not that number
	var out []seller
	for _, o := range open {
		ok, seen := member[o.OrganizationID]
		if !seen {
			ok = s.members.CanManage(ctx, o.OrganizationID, actorID)
			member[o.OrganizationID] = ok
		}
		if ok {
			out = append(out, seller{order: o, as: actorID})
			continue
		}
		if actor == "" {
			continue
		}
		as, seen := shop[o.StoreID]
		if !seen {
			phone, keeper, err := s.repo.ShopKeeper(ctx, o.StoreID, o.OrganizationID)
			if err != nil {
				return nil, err
			}
			if Number(phone) == actor {
				as = keeper
			}
			shop[o.StoreID] = as
		}
		if as != "" {
			out = append(out, seller{order: o, as: as})
		}
	}
	return out, nil
}

// Number reduces a phone number to its international digits, reading a local "0..." number as Congolese. Whole
// numbers are compared, never their endings.
func Number(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := strings.TrimPrefix(b.String(), "00")
	if len(d) == 10 && d[0] == '0' {
		d = "243" + d[1:]
	}
	if len(d) < 9 {
		return ""
	}
	return d
}

// Accept says the seller will serve the order; when says by when, and may come later.
func (s *Service) Accept(ctx context.Context, actorID, ref, when string) (*domain.SellerOrder, error) {
	o, actorID, err := s.find(ctx, actorID, ref)
	if err != nil {
		return nil, err
	}
	when = strings.TrimSpace(when)
	if len([]rune(when)) > 60 {
		return nil, domain.ErrSellerOrderInvalid
	}
	if o.Status != domain.SellerOrderNew && !(o.Status == domain.SellerOrderAccepted && when != "") {
		return o, domain.ErrSellerOrderState
	}
	from := o.Status
	if from == domain.SellerOrderNew {
		step := s.orders.Prepare
		if o.HasDelivery && s.parcels != nil {
			step = s.parcels.Prepare
		}
		if err := step(ctx, actorID, o.OrderID); err != nil {
			return o, err
		}
	}
	o.Status = domain.SellerOrderAccepted
	if when != "" {
		o.ReadyWhen = when
	}
	return o, s.repo.Move(ctx, o, from)
}

// Ready says the goods are packed: a courier is asked, or the buyer is told to come.
func (s *Service) Ready(ctx context.Context, actorID, ref string) (*domain.SellerOrder, error) {
	o, actorID, err := s.find(ctx, actorID, ref)
	if err != nil {
		return nil, err
	}
	if o.Status != domain.SellerOrderNew && o.Status != domain.SellerOrderAccepted {
		return o, domain.ErrSellerOrderState
	}
	from := o.Status
	if o.HasDelivery && s.parcels != nil {
		err = s.parcels.Ready(ctx, actorID, o.OrderID)
	} else if err = s.orders.Prepare(ctx, actorID, o.OrderID); err == nil {
		err = s.orders.MarkReady(ctx, actorID, o.OrderID)
	}
	if err != nil {
		return o, err
	}
	o.Status = domain.SellerOrderReady
	return o, s.repo.Move(ctx, o, from)
}

// Handover closes a collection: the buyer shows their code. A delivery closes with the delivery's own code.
func (s *Service) Handover(ctx context.Context, actorID, ref, code string) (*domain.SellerOrder, error) {
	o, actorID, err := s.find(ctx, actorID, ref)
	if err != nil {
		return nil, err
	}
	if o.HasDelivery {
		return o, domain.ErrSellerOrderInvalid
	}
	if !hmac.Equal([]byte(strings.TrimSpace(code)), []byte(s.PickupCode(o.OrderID))) {
		return o, domain.ErrWrongProofCode
	}
	if err := s.orders.Prepare(ctx, actorID, o.OrderID); err != nil && o.Status != domain.SellerOrderReady {
		return o, err
	}
	if err := s.orders.MarkReady(ctx, actorID, o.OrderID); err != nil {
		return o, err
	}
	if err := s.orders.Delivered(ctx, o.OrderID); err != nil {
		return o, err
	}
	from := o.Status
	o.Status = domain.SellerOrderDone
	return o, s.repo.Move(ctx, o, from)
}

// Refuse gives up an order not yet accepted, with the reason the buyer will read; the money goes back.
func (s *Service) Refuse(ctx context.Context, actorID, ref, reason string) (*domain.SellerOrder, error) {
	o, actorID, err := s.find(ctx, actorID, ref)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSuffix(strings.TrimSpace(reason), ".")
	if reason == "" || len([]rune(reason)) > 300 {
		return o, domain.ErrSellerOrderInvalid
	}
	if o.Status != domain.SellerOrderNew {
		return o, domain.ErrSellerOrderState
	}
	o.Status, o.Reason, o.RefundState = domain.SellerOrderRefused, reason, domain.RefundRequested
	if err := s.repo.Move(ctx, o, domain.SellerOrderNew); err != nil {
		return o, err
	}
	if o.HasDelivery && s.parcels != nil {
		_ = s.parcels.CancelForOrder(ctx, o.OrderID, reason)
	}
	return o, nil
}
