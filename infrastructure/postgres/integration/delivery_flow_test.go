package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application"
	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/application/hotel"
	"github.com/trezutil/trezutil/internal/domain"
)

// The whole delivery journey on real PostgreSQL with the real order use cases: the fee is a line of the order, the
// seller's steps drive the order, a courier takes the delivery, the buyer's code closes both.
func TestDelivery_FromOrderToHandover(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	rt, err := f.svc.CreateRoomType(ctx, hOwnerA, hotel.NewRoomType{StoreID: hStoreA, SellerID: hSellerA, CategoryID: hCategory, Title: "Ciment", Description: "x",
		PriceAmount: 40, PriceCurrency: "USD", MaxOccupancy: 2, Units: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.listings.PublishListing(ctx, hOwnerA, rt.ListingID); err != nil {
		t.Fatal(err)
	}

	orderRepo := postgres.NewOrderRepository(db)
	orders := application.NewOrderUseCases(orderRepo, postgres.NewListingRepository(db), postgres.NewSellerRepository(db), postgres.NewOrganizationRepository(db),
		postgres.NewUserRepository(db), postgres.NewInventoryRepository(db), postgres.NewFulfillmentRepository(db), nil)
	store := postgres.NewDeliveryStore(db)
	secret := []byte("integration-secret-0123456789")
	svc, err := delivery.New(store, delivery.NewOrderFlow(orders, orderRepo), delivery.NewMembers(postgres.NewOrganizationRepository(db), postgres.NewUserRepository(db)), secret, 1000)
	if err != nil {
		t.Fatal(err)
	}
	zone, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, time.Now())
	if err := store.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	in := delivery.PlaceInput{ZoneID: zone.ID, Address: "Avenue du Commerce 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001"}

	// 1. The order carries the fee as a line of its own: 2 x 40 + 5 = 85 USD. A retry changes nothing.
	lines := []domain.OrderLine{{ListingID: rt.ListingID, Quantity: 2}}
	order, err := orders.CreateOrderWithExtras(ctx, hGuest, lines, "deliv-1", svc.FeeLine(zone.ID))
	if err != nil {
		t.Fatal(err)
	}
	if order.TotalAmount.AmountMinor != 8500 || len(order.Items) != 2 || !domain.IsDeliveryLine(order.Items[1].ListingID) {
		t.Fatalf("order: %+v total %+v", order.Items, order.TotalAmount)
	}
	again, err := orders.CreateOrderWithExtras(ctx, hGuest, lines, "deliv-1", svc.FeeLine(zone.ID))
	if err != nil || again.ID != order.ID || again.TotalAmount.AmountMinor != 8500 {
		t.Fatalf("a retried order must be the same: %v %v", again, err)
	}
	d, err := svc.Place(ctx, hGuest, order, in)
	if err != nil {
		t.Fatal(err)
	}
	if d2, _ := svc.Place(ctx, hGuest, order, in); d2.ID != d.ID {
		t.Fatal("placing twice made two deliveries")
	}
	stored, _ := orderRepo.FindByID(ctx, order.ID)
	if stored.TotalAmount.AmountMinor != 8500 || len(stored.Items) != 2 {
		t.Fatalf("stored order: %+v", stored)
	}

	// 2. Not paid: invisible to the seller, and nothing can start.
	if list, _ := svc.ListForSeller(ctx, hOwnerA, hOrgA, nil, 10); len(list) != 0 {
		t.Fatalf("an unpaid delivery is not the seller's yet: %v", list)
	}
	if _, err := svc.StartPreparing(ctx, hOwnerA, d.ID); !errors.Is(err, domain.ErrDeliveryOrderNotPayable) {
		t.Fatalf("starting before payment: %v", err)
	}
	if _, err := svc.StartPreparing(ctx, hOwnerB, d.ID); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Fatalf("another seller must not see it: %v", err)
	}

	// 3. Paid (the payment service's job): the seller's two buttons drive the order too.
	if _, err := db.ExecContext(ctx, `UPDATE orders SET status = 'paid' WHERE id = $1`, order.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListForSeller(ctx, hOwnerA, hOrgA, nil, 10); len(list) != 1 {
		t.Fatalf("a paid delivery appears: %v", list)
	}
	if _, err := svc.StartPreparing(ctx, hOwnerA, d.ID); err != nil {
		t.Fatal(err)
	}
	if o, _ := orderRepo.FindByID(ctx, order.ID); o.Status != domain.OrderStatusProcessing {
		t.Fatalf("order after preparing: %s", o.Status)
	}
	if _, err := svc.MarkReady(ctx, hOwnerA, d.ID); err != nil {
		t.Fatal(err)
	}
	if o, _ := orderRepo.FindByID(ctx, order.ID); o.Status != domain.OrderStatusReadyForFulfillment {
		t.Fatalf("order after ready: %s", o.Status)
	}

	// 4. A courier (hOwnerB, approved by staff) takes it; the buyer's code closes the delivery and the order.
	c, _ := domain.NewCourier(hOwnerB, "Joël", "+243810000002", domain.VehicleMotorbike, []string{zone.ID}, time.Now())
	c.Approved, c.Online = true, true
	if err := store.CreateCourier(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AskCourier(ctx, hOwnerA, d.ID); err != nil {
		t.Fatal(err)
	}
	if board, _ := svc.Board(ctx, hOwnerB); len(board) != 1 || board[0].PayoutMinor != 450 {
		t.Fatalf("board: %+v", board)
	}
	if _, err := svc.Claim(ctx, hOwnerB, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReportPosition(ctx, hOwnerB, d.ID, -4.3276, 15.3136, 10); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReportPosition(ctx, hGuest, d.ID, -4.33, 15.32, 20); err != nil {
		t.Fatal(err)
	}
	if live, _ := svc.LiveFor(ctx, hGuest, d.ID); live.Other == nil || live.OtherName != "Joël" {
		t.Fatalf("the buyer sees the courier: %+v", live)
	}
	if _, err := svc.PickUp(ctx, hOwnerB, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(ctx, hOwnerB, d.ID, "ABCD"); !errors.Is(err, domain.ErrHandoverCodeWrong) {
		t.Fatalf("a wrong code: %v", err)
	}
	det, err := svc.ForBuyer(ctx, hGuest, order.ID)
	if err != nil || det.Code == "" {
		t.Fatalf("the buyer's code: %+v %v", det, err)
	}
	done, err := svc.Confirm(ctx, hOwnerB, d.ID, det.Code)
	if err != nil || done.Status != domain.ParcelDelivered {
		t.Fatalf("handover: %+v %v", done, err)
	}
	if o, _ := orderRepo.FindByID(ctx, order.ID); o.Status != domain.OrderStatusFulfilled {
		t.Fatalf("the order must be fulfilled by the handover: %s", o.Status)
	}
	if ps, _ := store.Positions(ctx, d.ID); len(ps) != 0 {
		t.Fatalf("positions kept: %v", ps)
	}
	if c2, _ := store.FindCourier(ctx, c.ID); c2.DeliveriesDone != 1 {
		t.Fatalf("courier count: %d", c2.DeliveriesDone)
	}

	// 5. Attaching a delivery to an order placed without one (the chat's way): the fee joins the total, once.
	plain, err := orders.CreateOrderWithLines(ctx, hGuest2, []domain.OrderLine{{ListingID: rt.ListingID, Quantity: 1}}, "plain-1")
	if err != nil {
		t.Fatal(err)
	}
	priced, d3, err := svc.Attach(ctx, hGuest2, plain.ID, in)
	if err != nil || priced.TotalAmount.AmountMinor != 4500 || d3 == nil {
		t.Fatalf("attach: %+v %v", priced, err)
	}
	if p2, _, err := svc.Attach(ctx, hGuest2, plain.ID, in); err != nil || p2.TotalAmount.AmountMinor != 4500 {
		t.Fatalf("attaching twice must not add the fee twice: %+v %v", p2, err)
	}
	if o, _ := orderRepo.FindByID(ctx, plain.ID); o.TotalAmount.AmountMinor != 4500 || o.PricingSnapshot == nil || o.PricingSnapshot.TotalAmount.AmountMinor != 4500 {
		t.Fatalf("stored attached order: %+v", o)
	}
	if _, _, err := svc.Attach(ctx, hGuest, plain.ID, in); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Fatalf("someone else's order: %v", err)
	}
}
