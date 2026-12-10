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
	"github.com/trezutil/trezutil/internal/application/sellerorders"
	"github.com/trezutil/trezutil/internal/domain"
)

const shopPhoneAccount = "00000000-0000-0000-0000-00000000f00d"

func TestSellerOrders_OnTheRealSchema(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	orderRepo := postgres.NewOrderRepository(db)
	uc := application.NewOrderUseCases(orderRepo, postgres.NewListingRepository(db), postgres.NewSellerRepository(db), postgres.NewOrganizationRepository(db),
		postgres.NewUserRepository(db), postgres.NewInventoryRepository(db), postgres.NewFulfillmentRepository(db), nil)
	members := delivery.NewMembers(postgres.NewOrganizationRepository(db), postgres.NewUserRepository(db))
	secret := []byte("integration-secret-0123456789")
	flow := delivery.NewOrderFlow(uc, orderRepo)
	deliveryStore := postgres.NewDeliveryStore(db)
	parcels, err := delivery.New(deliveryStore, flow, members, secret, 1000)
	if err != nil {
		t.Fatal(err)
	}
	store := postgres.NewSellerOrderStore(db)
	// The shop has its own number, held by an account that is not a member of the business.
	exec(t, f.db, `UPDATE stores SET phone = '0899 000 111' WHERE id = $1`, hStoreA)
	svc, err := sellerorders.New(store, flow, food.NewDeliveries(parcels), members, sellerorders.Options{
		Secret: secret, Phone: func(_ context.Context, userID string) string {
			switch userID {
			case shopPhoneAccount:
				return "+243899000111"
			case hOwnerB:
				return "+243899000112"
			}
			return "+243810000009"
		}})
	if err != nil {
		t.Fatal(err)
	}

	listing := testUUID()
	exec(t, f.db, `INSERT INTO listings (id, organization_id, seller_id, store_id, category_id, title, listing_type, pricing_model, price_amount, price_currency, status)
		VALUES ($1, $2, $3, $4, $5, 'Sac de riz 25 kg', 'physical_product', 'fixed', 30.00, 'USD', 'published')`, listing, hOrgA, hSellerA, hStoreA, hCategory)
	paidOrder := func(key string, zone *domain.DeliveryZone) string {
		t.Helper()
		o, err := uc.CreateOrderWithLines(ctx, hGuest, []domain.OrderLine{{ListingID: listing, Quantity: 2}}, key)
		if err != nil {
			t.Fatal(err)
		}
		if zone != nil {
			if _, _, err := parcels.Attach(ctx, hGuest, o.ID, delivery.PlaceInput{ZoneID: zone.ID, Address: "Avenue du Commerce 12", ReceiverName: "Awa", ReceiverPhone: "+243810000001"}); err != nil {
				t.Fatal(err)
			}
		}
		exec(t, f.db, `UPDATE orders SET status = 'paid', updated_at = NOW() WHERE id = $1`, o.ID)
		return o.ID
	}

	// An old paid order is not announced; a new one is, once.
	old := paidOrder("old", nil)
	exec(t, f.db, `UPDATE orders SET updated_at = NOW() - INTERVAL '3 days' WHERE id = $1`, old)
	first := paidOrder("first", nil)
	if n, err := svc.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	if n, err := svc.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("second sweep: %d %v", n, err)
	}
	ref := sellerorders.Ref(first)
	notices, err := svc.PendingNotices(ctx)
	if err != nil || len(notices) == 0 || !strings.Contains(notices[0].Text, "2 × Sac de riz 25 kg") || !strings.Contains(notices[0].Text, "60 USD") || len(notices[0].Choices) != 3 {
		t.Fatalf("alert: %+v %v", notices, err)
	}
	for _, n := range notices {
		if err := svc.NoticeSent(ctx, n); err != nil {
			t.Fatal(err)
		}
	}

	// Only the seller's people may answer.
	if _, err := svc.Accept(ctx, hGuest, ref, ""); !errors.Is(err, domain.ErrSellerOrderNotFound) {
		t.Fatalf("the buyer accepted: %v", err)
	}
	if _, err := svc.Accept(ctx, hOwnerB, ref, ""); !errors.Is(err, domain.ErrSellerOrderNotFound) {
		t.Fatalf("another seller accepted: %v", err)
	}

	// Silence is recalled once.
	exec(t, f.db, `UPDATE seller_orders SET created_at = NOW() - INTERVAL '3 hours' WHERE order_id = $1`, first)
	late, err := svc.PendingNotices(ctx)
	if err != nil || len(late) == 0 || late[0].Kind != "reminder" {
		t.Fatalf("reminder: %+v %v", late, err)
	}
	if err := svc.NoticeSent(ctx, late[0]); err != nil {
		t.Fatal(err)
	}
	if again, _ := svc.PendingNotices(ctx); len(again) != 0 {
		t.Fatalf("reminded twice: %+v", again)
	}

	// Accept, then say when: the buyer hears both, with the code to collect.
	if _, err := svc.Accept(ctx, hOwnerA, ref, ""); err != nil {
		t.Fatal(err)
	}
	code := svc.PickupCode(first)
	said := func(want string) {
		t.Helper()
		list, err := svc.PendingNotices(ctx)
		if err != nil || len(list) != 1 || list[0].Kind != "buyer" || !strings.Contains(list[0].Text, want) || !strings.Contains(list[0].Text, code) {
			t.Fatalf("buyer, want %q: %+v %v", want, list, err)
		}
		if err := svc.NoticeSent(ctx, list[0]); err != nil {
			t.Fatal(err)
		}
	}
	said("accepté")
	if _, err := svc.Accept(ctx, hOwnerA, ref, "demain"); err != nil {
		t.Fatal(err)
	}
	said("demain")
	if _, err := svc.Ready(ctx, hOwnerA, ref); err != nil {
		t.Fatal(err)
	}
	said("est prête")
	wrong := "0000"
	if code == wrong {
		wrong = "1111"
	}
	if _, err := svc.Handover(ctx, hOwnerA, ref, wrong); !errors.Is(err, domain.ErrWrongProofCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := svc.Handover(ctx, hOwnerA, ref, code); err != nil {
		t.Fatal(err)
	}
	if o, _ := orderRepo.FindByID(ctx, first); o.Status != domain.OrderStatusFulfilled {
		t.Fatalf("order: %s", o.Status)
	}

	// A delivery: the parcel follows the seller's answers.
	zone, _ := domain.NewDeliveryZone(nil, "Gombe", 300, "USD", 1, time.Now())
	if err := deliveryStore.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	carried := paidOrder("carried", zone)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	cref := sellerorders.Ref(carried)
	o, err := svc.Find(ctx, hOwnerA, cref)
	if err != nil || !o.HasDelivery || o.GoodsMinor != 6000 {
		t.Fatalf("delivery order: %+v %v", o, err)
	}
	if _, err := svc.Accept(ctx, hOwnerA, cref, "aujourd’hui"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Ready(ctx, hOwnerA, cref); err != nil {
		t.Fatal(err)
	}
	if p, err := parcels.OfOrder(ctx, carried); err != nil || (p.Status != domain.ParcelSeekingCourier && p.Status != domain.ParcelReady) {
		t.Fatalf("parcel: %+v %v", p, err)
	}

	// Out of stock: refused, queued for refund. Accepted elsewhere (web console): followed.
	refused := paidOrder("refused", nil)
	web := paidOrder("web", nil)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refuse(ctx, hOwnerA, sellerorders.Ref(refused), "article en rupture de stock"); err != nil {
		t.Fatal(err)
	}
	due, err := store.RefundsDue(ctx, 10)
	if err != nil || len(due) != 1 || due[0].OrderID != refused || due[0].OrganizationID != hOrgA {
		t.Fatalf("refunds due: %+v %v", due, err)
	}
	if n, err := store.SettleRefund(ctx, refused, domain.RefundDone); err != nil || n != 1 {
		t.Fatalf("settle: %d %v", n, err)
	}
	// The shop's number answers its orders, carried out as the business's owner; a near number does not.
	shopOrder := paidOrder("shop", nil)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Accept(ctx, hOwnerB, sellerorders.Ref(shopOrder), ""); !errors.Is(err, domain.ErrSellerOrderNotFound) {
		t.Fatalf("a near number accepted: %v", err)
	}
	if _, err := svc.Accept(ctx, shopPhoneAccount, sellerorders.Ref(shopOrder), "demain"); err != nil {
		t.Fatalf("the shop's number: %v", err)
	}
	if o, _ := orderRepo.FindByID(ctx, shopOrder); o.Status != domain.OrderStatusProcessing {
		t.Fatalf("order: %s", o.Status)
	}

	exec(t, f.db, `UPDATE orders SET status = 'confirmed' WHERE id = $1`, web)
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if o, err := svc.Find(ctx, hOwnerA, sellerorders.Ref(web)); err != nil || o.Status != domain.SellerOrderAccepted {
		t.Fatalf("followed the console: %+v %v", o, err)
	}
}
