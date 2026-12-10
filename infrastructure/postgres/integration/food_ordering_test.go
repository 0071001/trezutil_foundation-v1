package integration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application"
	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
)

// Food ordering end to end on real PostgreSQL with the real order and delivery services: a cart priced on the server,
// the order waiting for payment, the restaurant's answer, delivery or pickup, expiry and refunds.
func TestFoodOrdering_Journeys(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	orderRepo := postgres.NewOrderRepository(db)
	uc := application.NewOrderUseCases(orderRepo, postgres.NewListingRepository(db), postgres.NewSellerRepository(db), postgres.NewOrganizationRepository(db),
		postgres.NewUserRepository(db), postgres.NewInventoryRepository(db), postgres.NewFulfillmentRepository(db), nil)
	members := delivery.NewMembers(postgres.NewOrganizationRepository(db), postgres.NewUserRepository(db))
	deliveryStore := postgres.NewDeliveryStore(db)
	secret := []byte("integration-secret-0123456789")
	parcels, err := delivery.New(deliveryStore, delivery.NewOrderFlow(uc, orderRepo), members, secret, 1000)
	if err != nil {
		t.Fatal(err)
	}

	// The restaurant: an approved profile, always open, one dish with a required choice.
	restaurants := postgres.NewRestaurantStore(db)
	base := food.New(restaurants, members)
	if _, err := base.SaveProfile(ctx, hOwnerA, domain.Restaurant{StoreID: hStoreA, OrganizationID: hOrgA, Accepting: true, PrepMinutes: 20,
		MinOrderMinor: 500, Currency: "USD", PickupAllowed: true, Latitude: ptr(-4.31), Longitude: ptr(15.3)}); err != nil {
		t.Fatal(err)
	}
	allWeek := []domain.OpeningWindow{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		allWeek = append(allWeek, domain.OpeningWindow{Weekday: d, Open: 0, Close: 1440})
	}
	if err := base.SetHours(ctx, hOwnerA, hStoreA, allWeek); err != nil {
		t.Fatal(err)
	}
	dishID := testUUID()
	exec(t, f.db, `INSERT INTO listings (id, organization_id, seller_id, store_id, category_id, title, listing_type, pricing_model, price_amount, price_currency, status)
		VALUES ($1, $2, $3, $4, $5, 'Poulet braisé', 'food', 'fixed', 8.00, 'USD', 'published')`, dishID, hOrgA, hSellerA, hStoreA, hCategory)
	if err := base.SaveDish(ctx, hOwnerA, domain.Dish{ListingID: dishID, StoreID: hStoreA, Available: true, Groups: []domain.OptionGroup{
		{Name: "Accompagnement", Min: 1, Max: 1, Options: []domain.Option{{Name: "Frites", Available: true}, {Name: "Plantain", PriceDeltaMinor: 100, Available: true}}}}}); err != nil {
		t.Fatal(err)
	}
	exec(t, f.db, `UPDATE restaurants SET status = 'approved' WHERE store_id = $1`, hStoreA)
	zone, _ := domain.NewDeliveryZone(nil, "Gombe", 300, "USD", 1, time.Now())
	if err := deliveryStore.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}

	store := postgres.NewFoodOrderStore(db)
	newOrdering := func(window time.Duration) *food.Ordering {
		o, err := food.NewOrdering(base, store, food.NewOrders(uc, orderRepo), food.NewDeliveries(parcels), postgres.NewListingRepository(db), secret, window)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	svc := newOrdering(10 * time.Minute)

	menu, err := base.Menu(ctx, hStoreA)
	if err != nil {
		t.Fatal(err)
	}
	group := menu.Dishes[0].Groups[0]
	plantain := []domain.OptionChoice{{GroupID: group.ID, OptionIDs: []string{group.Options[1].ID}}}
	cart := food.Cart{StoreID: hStoreA, Mode: domain.FoodDelivery, ZoneID: zone.ID, Lines: []food.CartLine{{ListingID: dishID, Quantity: 2, Choices: plantain, Note: "bien cuit"}}}

	// The quote: 2 x (8 + 1) + 3 = 21 USD, priced by the server.
	quote, err := svc.Quote(ctx, cart)
	if err != nil {
		t.Fatal(err)
	}
	if quote.SubtotalMinor != 1800 || quote.FeeMinor != 300 || quote.TotalMinor != 2100 || len(quote.Zones) != 1 {
		t.Fatalf("quote: %+v", quote)
	}
	// What the menu does not allow is refused.
	bad := cart
	bad.Lines = []food.CartLine{{ListingID: dishID, Quantity: 1}}
	if _, err := svc.Quote(ctx, bad); !errors.Is(err, domain.ErrInvalidOptions) {
		t.Fatalf("a required choice left out: %v", err)
	}
	bad.Lines = []food.CartLine{{ListingID: testUUID(), Quantity: 1}}
	if _, err := svc.Quote(ctx, bad); !errors.Is(err, domain.ErrDishNotFound) {
		t.Fatalf("an unknown dish: %v", err)
	}

	checkout := food.Checkout{Cart: cart, Address: "Avenue du Commerce 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001", Note: "sonner deux fois", IdempotencyKey: "food-1"}
	placed, err := svc.Place(ctx, hGuest, checkout)
	if err != nil {
		t.Fatal(err)
	}
	if placed.Status != domain.FoodAwaitingPayment || placed.TotalMinor != 2100 || placed.Summary != "2 x Poulet braisé (Plantain) [bien cuit]" {
		t.Fatalf("placed: %+v", placed)
	}
	again, err := svc.Place(ctx, hGuest, checkout)
	if err != nil || again.OrderID != placed.OrderID {
		t.Fatalf("a retried checkout must be the same order: %v %v", again, err)
	}
	order, _ := orderRepo.FindByID(ctx, placed.OrderID)
	if order.TotalAmount.AmountMinor != 2100 || len(order.Items) != 2 || order.Items[0].UnitPrice.AmountMinor != 900 ||
		len(order.Items[0].Options) != 1 || order.Items[0].Options[0].Name != "Plantain" || order.Items[0].Note != "bien cuit" {
		t.Fatalf("order: %+v total %d", order.Items[0], order.TotalAmount.AmountMinor)
	}

	// Unpaid: the restaurant does not see it and cannot act on it.
	if board, err := svc.Board(ctx, hOwnerA, hStoreA); err != nil || len(board) != 0 {
		t.Fatalf("board before payment: %v %v", board, err)
	}
	if _, err := svc.Accept(ctx, hOwnerA, placed.OrderID, 20); !errors.Is(err, domain.ErrFoodWrongState) {
		t.Fatalf("accepting before payment: %v", err)
	}

	// Paid (as the payment's capture does): it reaches the restaurant with a deadline.
	pay := func(id string) { exec(t, f.db, `UPDATE orders SET status = 'paid' WHERE id = $1`, id) }
	pay(placed.OrderID)
	board, err := svc.Board(ctx, hOwnerA, hStoreA)
	if err != nil || len(board) != 1 || board[0].Status != domain.FoodAwaitingAcceptance || board[0].AcceptDeadline == nil {
		t.Fatalf("board after payment: %+v %v", board, err)
	}
	if _, err := svc.Get(ctx, hOwnerB, placed.OrderID); !errors.Is(err, domain.ErrFoodOrderNotFound) {
		t.Fatalf("another seller read the order: %v", err)
	}
	if _, err := svc.Accept(ctx, hGuest, placed.OrderID, 20); !errors.Is(err, domain.ErrFoodOrderNotFound) {
		t.Fatalf("the customer accepted their own order: %v", err)
	}
	accepted, err := svc.Accept(ctx, hOwnerA, placed.OrderID, 25)
	if err != nil || accepted.Status != domain.FoodPreparing || accepted.PrepMinutes != 25 {
		t.Fatalf("accept: %+v %v", accepted, err)
	}
	if _, err := svc.Cancel(ctx, hGuest, placed.OrderID); !errors.Is(err, domain.ErrFoodWrongState) {
		t.Fatalf("cancelling food being cooked: %v", err)
	}
	ready, err := svc.Ready(ctx, hOwnerA, placed.OrderID)
	if err != nil || ready.Status != domain.FoodReady {
		t.Fatalf("ready: %+v %v", ready, err)
	}
	parcel, err := parcels.OfOrder(ctx, placed.OrderID)
	if err != nil || parcel.Status != domain.ParcelSeekingCourier {
		t.Fatalf("a courier must be asked: %+v %v", parcel, err)
	}

	// Pickup: no fee, the customer's code closes it.
	pickup := food.Checkout{Cart: food.Cart{StoreID: hStoreA, Mode: domain.FoodPickup, Lines: []food.CartLine{{ListingID: dishID, Quantity: 1, Choices: plantain}}}, IdempotencyKey: "food-2"}
	second, err := svc.Place(ctx, hGuest, pickup)
	if err != nil || second.TotalMinor != 900 {
		t.Fatalf("pickup: %+v %v", second, err)
	}
	pay(second.OrderID)
	if _, err := svc.Get(ctx, hGuest, second.OrderID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Accept(ctx, hOwnerA, second.OrderID, 15); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Ready(ctx, hOwnerA, second.OrderID); err != nil {
		t.Fatal(err)
	}
	code := svc.PickupCode(second.OrderID)
	wrong := "0000"
	if code == wrong {
		wrong = "1111"
	}
	if _, err := svc.Handover(ctx, hOwnerA, second.OrderID, wrong); !errors.Is(err, domain.ErrWrongProofCode) {
		t.Fatalf("a wrong code: %v", err)
	}
	done, err := svc.Handover(ctx, hOwnerA, second.OrderID, code)
	if err != nil || done.Status != domain.FoodCompleted {
		t.Fatalf("handover: %+v %v", done, err)
	}
	if o, _ := orderRepo.FindByID(ctx, second.OrderID); o.Status != domain.OrderStatusFulfilled && o.Status != domain.OrderStatusCompleted {
		t.Fatalf("the order must be fulfilled: %s", o.Status)
	}

	// Refused by the restaurant: reason kept, refund asked, delivery dropped.
	checkout.IdempotencyKey = "food-3"
	third, err := svc.Place(ctx, hGuest, checkout)
	if err != nil {
		t.Fatal(err)
	}
	pay(third.OrderID)
	if _, err := svc.Reject(ctx, hOwnerA, third.OrderID, ""); !errors.Is(err, domain.ErrFoodNotOrderable) {
		t.Fatalf("a refusal needs a reason: %v", err)
	}
	rejected, err := svc.Reject(ctx, hOwnerA, third.OrderID, "plus de poulet")
	if err != nil || rejected.Status != domain.FoodRejected || rejected.RefundState != domain.RefundRequested {
		t.Fatalf("reject: %+v %v", rejected, err)
	}
	if p, _ := parcels.OfOrder(ctx, third.OrderID); p.Status != domain.ParcelCancelled {
		t.Fatalf("the delivery of a refused order: %s", p.Status)
	}

	// Nobody answers: the sweeper expires it and asks for the refund.
	quick := newOrdering(time.Millisecond)
	checkout.IdempotencyKey = "food-4"
	fourth, err := quick.Place(ctx, hGuest, checkout)
	if err != nil {
		t.Fatal(err)
	}
	pay(fourth.OrderID)
	if _, err := quick.Sweep(ctx); err != nil { // sees the payment
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	changed, err := quick.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := store.Get(ctx, fourth.OrderID)
	if got.Status != domain.FoodExpired || got.RefundState != domain.RefundRequested || len(changed) == 0 {
		t.Fatalf("expiry: %+v changed %d", got, len(changed))
	}
	due, err := store.RefundsDue(ctx, 10)
	if err != nil || len(due) != 2 {
		t.Fatalf("refunds due: %d %v", len(due), err)
	}
	if _, err := store.SettleRefund(ctx, fourth.OrderID, domain.RefundDone); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SettleRefund(ctx, fourth.OrderID, domain.RefundDone); !errors.Is(err, domain.ErrFoodWrongState) {
		t.Fatalf("a refund settled twice: %v", err)
	}

	// Never paid: cancelled after the limit, with nothing to refund.
	checkout.IdempotencyKey = "food-5"
	fifth, err := svc.Place(ctx, hGuest, checkout)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, f.db, `UPDATE food_orders SET created_at = NOW() - INTERVAL '1 hour' WHERE order_id = $1`, fifth.OrderID)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	stale, _ := store.Get(ctx, fifth.OrderID)
	if o, _ := orderRepo.FindByID(ctx, fifth.OrderID); stale.Status != domain.FoodCancelled || stale.RefundState != domain.RefundNone || o.Status != domain.OrderStatusCancelled {
		t.Fatalf("unpaid: %+v order %s", stale, o.Status)
	}

	// A closed or paused restaurant takes nothing; the minimum is enforced.
	if err := base.SetAccepting(ctx, hOwnerA, hStoreA, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Quote(ctx, cart); !errors.Is(err, domain.ErrFoodNotOrderable) {
		t.Fatalf("paused: %v", err)
	}
	if err := base.SetAccepting(ctx, hOwnerA, hStoreA, true); err != nil {
		t.Fatal(err)
	}
	exec(t, f.db, `UPDATE restaurants SET min_order_minor = 5000 WHERE store_id = $1`, hStoreA)
	if _, err := svc.Quote(ctx, cart); !errors.Is(err, domain.ErrFoodNotOrderable) {
		t.Fatalf("under the minimum: %v", err)
	}

	// What is announced on WhatsApp: the restaurant learns of a waiting order with the words to answer it; the customer
	// of a pickup gets the code; each state once.
	svc.WithContacts(food.Contacts{
		Customer:   func(context.Context, string) string { return "+243810000001" },
		Restaurant: func(context.Context, string) string { return "+243810000002" },
	})
	exec(t, f.db, `UPDATE restaurants SET min_order_minor = 0 WHERE store_id = $1`, hStoreA)
	checkout.IdempotencyKey = "food-6"
	sixth, err := svc.Place(ctx, hGuest, checkout)
	if err != nil {
		t.Fatal(err)
	}
	drain := func() []food.Notice {
		t.Helper()
		var all []food.Notice
		pending, err := svc.PendingNotices(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range pending {
			if n.OrderID == sixth.OrderID {
				all = append(all, n)
			}
			if err := svc.NoticeSent(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		return all
	}
	drain() // earlier orders; an unpaid one says nothing
	pay(sixth.OrderID)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	told := drain()
	if len(told) != 2 || told[0].Kind != "restaurant" || told[0].Phone != "+243810000002" || !strings.Contains(told[0].Text, "accepter "+food.Ref(sixth.OrderID)) || told[1].Kind != "customer" {
		t.Fatalf("notices of a waiting order: %+v", told)
	}
	if again := drain(); len(again) != 0 {
		t.Fatalf("announced twice: %+v", again)
	}
	mine, err := svc.ForRestaurant(ctx, hOwnerA, food.Ref(sixth.OrderID))
	if err != nil || mine.OrderID != sixth.OrderID {
		t.Fatalf("by reference: %v %v", mine, err)
	}
	if _, err := svc.ForRestaurant(ctx, hOwnerB, food.Ref(sixth.OrderID)); !errors.Is(err, domain.ErrFoodOrderNotFound) {
		t.Fatalf("another restaurant resolved the reference: %v", err)
	}
}
