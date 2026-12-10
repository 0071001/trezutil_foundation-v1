package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
)

// everyone: the owner manages the organization named; "admin" is platform staff.
type foodMembers map[string]string // userID -> organizationID

func (m foodMembers) CanManage(_ context.Context, org, user string) bool { return m[user] == org }
func (m foodMembers) IsStaff(_ context.Context, user string) bool      { return user == "admin" }

type restaurantFixture struct {
	org, owner, store, seller, category, dish string
}

func makeRestaurantStore(t *testing.T, db *TestDB, ctx context.Context, slug string) restaurantFixture {
	t.Helper()
	f := restaurantFixture{org: testUUID(), owner: testUUID(), store: testUUID(), seller: testUUID(), category: testUUID(), dish: testUUID()}
	createTestOrganization(t, db, ctx, f.org)
	exec(t, db, `INSERT INTO stores (id, organization_id, name, slug, phone, country, city) VALUES ($1, $2, $3, $4, '+243812345678', 'CD', 'Kinshasa')`, f.store, f.org, "Chez "+slug, slug)
	exec(t, db, `INSERT INTO seller_profiles (id, organization_id, seller_type, display_name, phone) VALUES ($1, $2, 'business', 'S', '+243812345678')`, f.seller, f.org)
	exec(t, db, `INSERT INTO categories (id, name, slug) VALUES ($1, 'Repas', $2)`, f.category, "repas-"+slug)
	exec(t, db, `INSERT INTO listings (id, organization_id, seller_id, store_id, category_id, title, listing_type, pricing_model, price_amount, price_currency, status)
		VALUES ($1, $2, $3, $4, $5, 'Poulet mayo', 'food', 'fixed', 7.50, 'USD', 'published')`, f.dish, f.org, f.seller, f.store, f.category)
	return f
}

func ptr(f float64) *float64 { return &f }

// Restaurant profile, menu, validation and "near me" on real PostgreSQL (migration 000057).
func TestRestaurants_ProfileMenuApprovalAndNearby(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()

	gombe := makeRestaurantStore(t, db, ctx, "gombe") // near the customer
	lemba := makeRestaurantStore(t, db, ctx, "lemba") // far (~9 km)
	draft := makeRestaurantStore(t, db, ctx, "draft") // right next door but never approved
	members := foodMembers{gombe.owner: gombe.org, lemba.owner: lemba.org, draft.owner: draft.org}
	repo := postgres.NewRestaurantStore(db.DB)
	svc := food.New(repo, members)

	customerLat, customerLng := -4.3100, 15.3000
	profile := func(f restaurantFixture, lat, lng float64) domain.Restaurant {
		return domain.Restaurant{StoreID: f.store, OrganizationID: f.org, Accepting: true, Cuisines: []string{" Congolaise ", "grill", "grill"},
			PrepMinutes: 20, MinOrderMinor: 500, Currency: "usd", PickupAllowed: true, Latitude: ptr(lat), Longitude: ptr(lng)}
	}

	// Another organization cannot create or change a restaurant on a store that is not its own.
	if _, err := svc.SaveProfile(ctx, lemba.owner, domain.Restaurant{StoreID: gombe.store, OrganizationID: lemba.org, PrepMinutes: 10, Currency: "USD"}); !errors.Is(err, domain.ErrRestaurantNotFound) {
		t.Fatalf("a foreign store must be refused: %v", err)
	}
	if _, err := svc.SaveProfile(ctx, lemba.owner, profile(gombe, customerLat, customerLng)); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("not a member: %v", err)
	}
	saved, err := svc.SaveProfile(ctx, gombe.owner, profile(gombe, -4.3120, 15.3050))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != domain.RestaurantDraft || saved.Currency != "USD" || len(saved.Cuisines) != 2 || saved.Name != "Chez gombe" {
		t.Fatalf("saved profile: %+v", saved)
	}
	if _, err := svc.SaveProfile(ctx, lemba.owner, profile(lemba, -4.3900, 15.3200)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile(ctx, draft.owner, profile(draft, customerLat, customerLng)); err != nil {
		t.Fatal(err)
	}

	// Submitting needs hours and a published dish on the menu.
	if err := svc.SubmitForReview(ctx, gombe.owner, gombe.store); !errors.Is(err, food.ErrNotReady) {
		t.Fatalf("an empty restaurant was submitted: %v", err)
	}
	allWeek := []domain.OpeningWindow{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		allWeek = append(allWeek, domain.OpeningWindow{Weekday: d, Open: 0, Close: 1440})
	}
	for _, f := range []restaurantFixture{gombe, lemba} {
		if err := svc.SetHours(ctx, f.owner, f.store, allWeek); err != nil {
			t.Fatal(err)
		}
		section, err := svc.SaveSection(ctx, f.owner, domain.MenuSection{StoreID: f.store, Name: "Plats"})
		if err != nil {
			t.Fatal(err)
		}
		err = svc.SaveDish(ctx, f.owner, domain.Dish{ListingID: f.dish, StoreID: f.store, SectionID: section.ID, Available: true, Allergens: []string{"oeuf"},
			Groups: []domain.OptionGroup{{Name: "Accompagnement", Min: 1, Max: 1, Options: []domain.Option{
				{Name: "Frites", Available: true}, {Name: "Banane plantain", PriceDeltaMinor: 100, Available: true}}}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.SubmitForReview(ctx, f.owner, f.store); err != nil {
			t.Fatalf("submit: %v", err)
		}
	}
	// A dish of another restaurant cannot be put on this menu.
	if err := svc.SaveDish(ctx, gombe.owner, domain.Dish{ListingID: lemba.dish, StoreID: gombe.store, Available: true}); !errors.Is(err, domain.ErrDishNotFound) {
		t.Fatalf("a foreign dish was accepted: %v", err)
	}

	// Validation is the administrator's alone; until then nobody sees the restaurant.
	if err := svc.Decide(ctx, gombe.owner, gombe.store, food.Approve, ""); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("an owner approved their own restaurant: %v", err)
	}
	near := domain.NearbyQuery{Latitude: customerLat, Longitude: customerLng, RadiusKm: 5}
	if cards, err := svc.Nearby(ctx, near); err != nil || len(cards) != 0 {
		t.Fatalf("nothing is approved yet: %v %v", cards, err)
	}
	if _, err := svc.Menu(ctx, gombe.store); !errors.Is(err, domain.ErrRestaurantNotFound) {
		t.Fatalf("an unapproved menu is public: %v", err)
	}
	pending, err := svc.Pending(ctx, "admin")
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending: %d %v", len(pending), err)
	}
	for _, f := range []restaurantFixture{gombe, lemba} {
		if err := svc.Decide(ctx, "admin", f.store, food.Approve, ""); err != nil {
			t.Fatal(err)
		}
	}

	// Near me: only approved restaurants inside the radius, with the distance.
	cards, err := svc.Nearby(ctx, near)
	if err != nil || len(cards) != 1 || cards[0].Restaurant.StoreID != gombe.store {
		t.Fatalf("5 km: %+v %v", cards, err)
	}
	if cards[0].Km < 0.4 || cards[0].Km > 0.8 || cards[0].State != domain.OrderableNow {
		t.Fatalf("distance %.2f km, state %q", cards[0].Km, cards[0].State)
	}
	wide := near
	wide.RadiusKm = 20
	cards, err = svc.Nearby(ctx, wide)
	if err != nil || len(cards) != 2 || cards[0].Restaurant.StoreID != gombe.store || cards[1].Km < 8 || cards[1].Km > 10 {
		t.Fatalf("20 km, nearest first: %+v %v", cards, err)
	}
	// Cuisine filter, in any spelling of case.
	byCuisine := wide
	byCuisine.Cuisine = "CONGOLAISE"
	if cards, _ := svc.Nearby(ctx, byCuisine); len(cards) != 2 {
		t.Fatalf("cuisine filter: %d", len(cards))
	}
	byCuisine.Cuisine = "italienne"
	if cards, _ := svc.Nearby(ctx, byCuisine); len(cards) != 0 {
		t.Fatal("a cuisine nobody serves")
	}
	// A paused restaurant comes after the open ones, and disappears with "open only".
	if err := svc.SetAccepting(ctx, gombe.owner, gombe.store, false); err != nil {
		t.Fatal(err)
	}
	cards, _ = svc.Nearby(ctx, wide)
	if len(cards) != 2 || cards[0].Restaurant.StoreID != lemba.store || cards[1].State != domain.PausedByRestaurant {
		t.Fatalf("paused last: %+v", cards)
	}
	openOnly := wide
	openOnly.OpenOnly = true
	if cards, _ := svc.Nearby(ctx, openOnly); len(cards) != 1 {
		t.Fatalf("open only: %d", len(cards))
	}
	if _, err := svc.Nearby(ctx, domain.NearbyQuery{}); !errors.Is(err, domain.ErrInvalidRestaurant) {
		t.Fatalf("a missing position (0,0) must be refused: %v", err)
	}

	// The menu: sections, the dish with its server price and options, sold out marked.
	menu, err := svc.Menu(ctx, gombe.store)
	if err != nil {
		t.Fatal(err)
	}
	if len(menu.Sections) != 1 || len(menu.Dishes) != 1 || len(menu.Hours) != 7 {
		t.Fatalf("menu: %+v", menu)
	}
	dish := menu.Dishes[0]
	if dish.PriceMinor != 750 || !dish.Orderable() || len(dish.Groups) != 1 || len(dish.Groups[0].Options) != 2 {
		t.Fatalf("dish: %+v", dish)
	}
	unit, chosen, err := domain.PriceDish(dish.PriceMinor, dish.Groups, []domain.OptionChoice{{GroupID: dish.Groups[0].ID, OptionIDs: []string{dish.Groups[0].Options[1].ID}}})
	if err != nil || unit != 850 || chosen[0].Name != "Banane plantain" {
		t.Fatalf("priced: %d %+v %v", unit, chosen, err)
	}
	if err := svc.SetDishAvailable(ctx, gombe.owner, gombe.store, gombe.dish, false); err != nil {
		t.Fatal(err)
	}
	if menu, _ = svc.Menu(ctx, gombe.store); menu.Dishes[0].Orderable() {
		t.Fatal("a sold-out dish is still orderable")
	}

	// Suspension needs a reason and hides the restaurant at once.
	if err := svc.Decide(ctx, "admin", gombe.store, food.Suspend, ""); err == nil {
		t.Fatal("suspended without a reason")
	}
	if err := svc.Decide(ctx, "admin", gombe.store, food.Suspend, "hygiène à vérifier"); err != nil {
		t.Fatal(err)
	}
	if cards, _ := svc.Nearby(ctx, wide); len(cards) != 1 {
		t.Fatalf("suspended is still listed: %d", len(cards))
	}
}
