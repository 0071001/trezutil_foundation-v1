package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application"
	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/application/signup"
	"github.com/trezutil/trezutil/internal/application/supplieronboarding"
	"github.com/trezutil/trezutil/internal/domain"
)

// A person known only by their number registers a business and can publish at once.
func TestSignup_OnTheRealSchema(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	users := postgres.NewUserRepository(db)
	orgs := postgres.NewOrganizationRepository(db)
	stores := postgres.NewStoreRepository(db)
	svc := signup.New(users, orgs, orgs, stores, application.NewStoreUseCases(stores, orgs, users, nil),
		supplieronboarding.NewService(postgres.NewSupplierOnboardingStore(db), orgs, users, nil))

	u := domain.NewUser("+243810009999", "Trezutil user")
	if err := users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if a, err := svc.Account(ctx, u.ID); err != nil || a.Name != "" || a.OrganizationID != "" {
		t.Fatalf("a new number: %+v %v", a, err)
	}
	if err := svc.SetName(ctx, u.ID, "  Awa   Kabeya "); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterSupplier(ctx, u.ID, "Quincaillerie Mbala", "Limete", "ciment et fers"); err != nil {
		t.Fatal(err)
	}
	a, err := svc.Account(ctx, u.ID)
	if err != nil || a.Name != "Awa Kabeya" || a.Business != "Quincaillerie Mbala" || !a.HasShop {
		t.Fatalf("after registering: %+v %v", a, err)
	}
	publisher := publishing.NewService(nil, orgs, orgs, postgres.NewSellerRepository(db), stores, postgres.NewCategoryRepository(db), postgres.NewListingImageStore(db), "https://trezutil.test")
	target, err := publisher.Target(ctx, u.ID)
	if err != nil || target.OrganizationID != a.OrganizationID || target.StoreID == "" || target.SellerID == "" {
		t.Fatalf("publishing target: %+v %v", target, err)
	}
	if err := svc.RegisterSupplier(ctx, u.ID, "Une autre", "Gombe", "habits"); !errors.Is(err, supplieronboarding.ErrActiveApplication) {
		t.Fatalf("a second registration: %v", err)
	}

	// Registered on the website: the shop is there too, once.
	v := domain.NewUser("+243810008888", "Trezutil user")
	if err := users.Create(ctx, v); err != nil {
		t.Fatal(err)
	}
	web := supplieronboarding.NewService(postgres.NewSupplierOnboardingStore(db), orgs, users, nil)
	if _, err := web.Start(ctx, v.ID, supplieronboarding.Details{LegalName: "Ets Lili", Phone: v.Phone, City: "Gombe"}); err != nil {
		t.Fatal(err)
	}
	fromWeb, err := publisher.Target(ctx, v.ID)
	if err != nil {
		t.Fatalf("a website registration must be able to publish: %v", err)
	}
	if list, err := stores.FindByOrganizationID(ctx, fromWeb.OrganizationID); err != nil || len(list) != 1 || list[0].Name != "Ets Lili" {
		t.Fatalf("shops: %+v %v", list, err)
	}

	// An older business without a shop: the chat opens it.
	exec(t, f.db, `DELETE FROM stores WHERE organization_id = $1`, fromWeb.OrganizationID)
	if _, err := publisher.Target(ctx, v.ID); !errors.Is(err, publishing.ErrNoShop) {
		t.Fatalf("expected no shop: %v", err)
	}
	if err := svc.OpenShop(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := publisher.Target(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
}
