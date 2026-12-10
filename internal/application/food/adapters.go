package food

import (
	"context"
	"errors"

	"github.com/trezutil/trezutil/internal/application"
	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
)

// NewOrders drives the order core for food orders, through the same steps the delivery engine uses.
func NewOrders(uc *application.OrderUseCases, repo domain.OrderRepository) Orders {
	return orderBridge{uc: uc, repo: repo, flow: delivery.NewOrderFlow(uc, repo)}
}

type orderBridge struct {
	uc   *application.OrderUseCases
	repo domain.OrderRepository
	flow delivery.OrderFlow
}

func (b orderBridge) CreatePricedOrder(ctx context.Context, customerID, organizationID, sellerID, storeID, currency string, items []*domain.OrderItem, key string) (*domain.Order, error) {
	return b.uc.CreatePricedOrder(ctx, customerID, organizationID, sellerID, storeID, currency, items, key)
}

func (b orderBridge) Order(ctx context.Context, id string) (*domain.Order, error) {
	return b.repo.FindByID(ctx, id)
}

// CancelUnpaid cancels, as its buyer, an order nothing was paid for.
func (b orderBridge) CancelUnpaid(ctx context.Context, orderID string) error {
	o, err := b.repo.FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	if o.Status == domain.OrderStatusCancelled {
		return nil
	}
	if paid(o.Status) {
		return errors.New("the order is paid: it is refunded, not cancelled")
	}
	return b.uc.CancelOrder(ctx, o.CustomerID, orderID)
}

// Fulfil carries a paid pickup order to its end, step by step.
func (b orderBridge) Fulfil(ctx context.Context, orderID, actorID string) error {
	if err := b.flow.Prepare(ctx, actorID, orderID); err != nil {
		return err
	}
	if err := b.flow.MarkReady(ctx, actorID, orderID); err != nil {
		return err
	}
	return b.flow.Delivered(ctx, orderID)
}

// NewDeliveries drives the delivery engine for food orders.
func NewDeliveries(s *delivery.Service) Deliveries { return deliveryBridge{s: s} }

type deliveryBridge struct{ s *delivery.Service }

func (b deliveryBridge) Zones(ctx context.Context, organizationID string) ([]*domain.DeliveryZone, error) {
	options, err := b.s.Options(ctx, organizationID)
	if err != nil || !options.Offers {
		return nil, err
	}
	return options.Zones, nil
}

func (b deliveryBridge) Attach(ctx context.Context, buyerID, orderID, address, name, phone, zoneID, note string) (*domain.Order, error) {
	order, _, err := b.s.Attach(ctx, buyerID, orderID, delivery.PlaceInput{ZoneID: zoneID, Address: address, ReceiverName: name, ReceiverPhone: phone, Note: note})
	return order, err
}

func (b deliveryBridge) Prepare(ctx context.Context, actorID, orderID string) error {
	d, err := b.s.OfOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if d.Status != domain.ParcelPlaced {
		return nil
	}
	_, err = b.s.StartPreparing(ctx, actorID, d.ID)
	return err
}

// Ready marks the parcel ready and asks the couriers of the zone; a restaurant that delivers itself can take the
// request back from its deliveries screen.
func (b deliveryBridge) Ready(ctx context.Context, actorID, orderID string) error {
	d, err := b.s.OfOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if d.Status == domain.ParcelPlaced {
		if _, err := b.s.StartPreparing(ctx, actorID, d.ID); err != nil {
			return err
		}
		d.Status = domain.ParcelPreparing
	}
	if d.Status == domain.ParcelPreparing {
		if _, err := b.s.MarkReady(ctx, actorID, d.ID); err != nil {
			return err
		}
	}
	// Not every restaurant accepts couriers: that refusal leaves the parcel ready, which is right.
	_, _ = b.s.AskCourier(ctx, actorID, d.ID)
	return nil
}

func (b deliveryBridge) CancelForOrder(ctx context.Context, orderID, reason string) error {
	return b.s.CancelForOrder(ctx, orderID, reason)
}

func (b deliveryBridge) Status(ctx context.Context, orderID string) (domain.DeliveryStatus, error) {
	d, err := b.s.OfOrder(ctx, orderID)
	if err != nil {
		return "", err
	}
	return d.Status, nil
}
