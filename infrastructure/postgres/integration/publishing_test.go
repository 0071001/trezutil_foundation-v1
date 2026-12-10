package integration

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// An offer published from WhatsApp, on real PostgreSQL with the real listing use cases: the seller's business and shop
// are found, the photo is kept and served, the offer is created and put on sale with its price, photo and stock.
func TestPublishing_FromAPhotoAndAFewLines(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	orgs := postgres.NewOrganizationRepository(db)
	images := postgres.NewListingImageStore(db)
	svc := publishing.NewService(f.listings, orgs, orgs, postgres.NewSellerRepository(db), postgres.NewStoreRepository(db), postgres.NewCategoryRepository(db), images, "https://trezutil.test")

	if _, err := svc.Target(ctx, hGuest); !errors.Is(err, publishing.ErrNotSupplier) {
		t.Fatalf("a buyer has no business: %v", err)
	}
	if _, err := svc.Target(ctx, hStaffA); !errors.Is(err, publishing.ErrNotSupplier) {
		t.Fatalf("plain staff cannot publish: %v", err)
	}
	target, err := svc.Target(ctx, hOwnerA)
	if err != nil || target.OrganizationID != hOrgA || target.StoreID != hStoreA || target.SellerID != hSellerA {
		t.Fatalf("target: %+v %v", target, err)
	}

	if _, err := svc.SavePhoto(ctx, hOwnerA, []byte("not a picture")); !errors.Is(err, domain.ErrInvalidListingImage) {
		t.Fatalf("a non-picture: %v", err)
	}
	url, err := svc.SavePhoto(ctx, hOwnerA, tinyPNG(t))
	if err != nil || len(url) < 40 {
		t.Fatalf("photo: %q %v", url, err)
	}
	id := url[len("https://trezutil.test/api/v1/listing-images/"):]
	if mime, data, err := images.Get(ctx, id); err != nil || mime != "image/png" || len(data) == 0 {
		t.Fatalf("stored photo: %q %d %v", mime, len(data), err)
	}
	if _, _, err := images.Get(ctx, "nope"); !errors.Is(err, domain.ErrListingImageNotFound) {
		t.Fatalf("unknown photo: %v", err)
	}

	cats, err := svc.Categories(ctx)
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories: %v %v", cats, err)
	}
	fields := publishing.Parse("Ciment Lafarge 50 kg, sac neuf\n12 $ négociable stock 40")
	listing, err := svc.Publish(ctx, hOwnerA, target, publishing.Draft{Fields: fields, Photos: []string{url}, CategoryID: cats[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := postgres.NewListingRepository(db).FindByID(ctx, listing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.ListingStatusPublished || stored.Title != "Ciment Lafarge 50 kg" || stored.PriceAmount != 12 || stored.PriceCurrency != "USD" ||
		stored.PricingModel != domain.PricingModelNegotiable || stored.OrganizationID != hOrgA || stored.Description == nil || *stored.Description != "sac neuf" {
		t.Fatalf("listing: %+v", stored)
	}
	media, _ := f.listings.ListingMedia(ctx, listing.ID)
	if len(media) != 1 || media[0].URL != url || !media[0].Primary {
		t.Fatalf("media: %+v", media)
	}
	if _, err := svc.Publish(ctx, hOwnerA, target, publishing.Draft{Fields: publishing.Fields{Title: "Sans prix"}, CategoryID: cats[0].ID}); err == nil {
		t.Fatal("an incomplete offer was published")
	}
}

// What a restaurant publishes by chat is a dish: a food listing, on its menu, with its photo.
func TestPublishing_ARestaurantsOfferBecomesADishOfItsMenu(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	orgs := postgres.NewOrganizationRepository(db)
	restaurants := postgres.NewRestaurantStore(db)
	svc := publishing.NewService(f.listings, orgs, orgs, postgres.NewSellerRepository(db), postgres.NewStoreRepository(db),
		postgres.NewCategoryRepository(db), postgres.NewListingImageStore(db), "https://trezutil.test").WithRestaurants(restaurants)
	target, err := svc.Target(ctx, hOwnerA)
	if err != nil {
		t.Fatal(err)
	}
	if err := restaurants.Upsert(ctx, &domain.Restaurant{StoreID: target.StoreID, OrganizationID: target.OrganizationID, Accepting: true, Cuisines: []string{}, PrepMinutes: 20, Currency: "USD"}); err != nil {
		t.Fatal(err)
	}
	url, err := svc.SavePhoto(ctx, hOwnerA, tinyPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	cats, err := svc.Categories(ctx)
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories: %v", err)
	}
	listing, err := svc.Publish(ctx, hOwnerA, target, publishing.Draft{Fields: publishing.Parse("Poulet braisé\n8 $"), Photos: []string{url}, CategoryID: cats[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	dishes, err := restaurants.Dishes(ctx, target.StoreID)
	if err != nil || len(dishes) != 1 {
		t.Fatalf("menu: %+v %v", dishes, err)
	}
	d := dishes[0]
	if d.ListingID != listing.ID || d.Title != "Poulet braisé" || d.PriceMinor != 800 || d.ImageURL != url || !d.Orderable() {
		t.Fatalf("dish: %+v", d)
	}
}
