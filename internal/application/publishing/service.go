package publishing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/trezutil/trezutil/internal/domain"
)

// Errors a seller can be told about.
var (
	ErrNotSupplier = errors.New("this person has no business yet")
	ErrNoShop      = errors.New("the business has no shop or seller profile yet")
)

// Listings is the offer use cases the service needs.
type Listings interface {
	CreateListing(ctx context.Context, actorID string, listing *domain.Listing, attributes []*domain.AttributeValue, media []*domain.ListingMedia, availability *domain.ListingAvailability, locations []*domain.ListingLocation) error
	PublishListing(ctx context.Context, actorID string, listingID string) error
}

// Memberships lists the businesses a person belongs to.
type Memberships interface {
	FindMembershipsByUserID(ctx context.Context, userID string) ([]domain.OrganizationMember, error)
}

// Service publishes offers for sellers.
type Service struct {
	listings    Listings
	memberships Memberships
	orgs        domain.OrganizationRepository
	sellers     domain.SellerRepository
	stores      domain.StoreRepository
	categories  domain.CategoryRepository
	images      domain.ListingImageStore
	publicURL   string
	restaurants Menus
}

// Menus is what publishing needs to know about restaurants: whether a shop is one, and how to put a dish on its menu.
type Menus interface {
	Get(ctx context.Context, storeID string) (*domain.Restaurant, error)
	SaveDish(ctx context.Context, d domain.Dish) error
}

// WithRestaurants makes what a restaurant publishes a dish of its menu.
func (s *Service) WithRestaurants(m Menus) *Service {
	s.restaurants = m
	return s
}

// NewService creates the service. publicURL is the address of the site (photos are served under it).
func NewService(l Listings, m Memberships, orgs domain.OrganizationRepository, sellers domain.SellerRepository, stores domain.StoreRepository,
	categories domain.CategoryRepository, images domain.ListingImageStore, publicURL string) *Service {
	return &Service{listings: l, memberships: m, orgs: orgs, sellers: sellers, stores: stores, categories: categories, images: images, publicURL: strings.TrimRight(publicURL, "/")}
}

// Target is where a person's offers are published.
type Target struct {
	OrganizationID, OrganizationName, SellerID, StoreID string
}

// Target finds the business, seller profile and shop a person publishes with. A person who manages several businesses
// publishes with the first that has a shop.
func (s *Service) Target(ctx context.Context, userID string) (*Target, error) {
	members, err := s.memberships.FindMembershipsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	any := false
	for _, m := range members {
		if m.Role != domain.OrganizationRoleOwner && m.Role != domain.OrganizationRoleAdmin && m.Role != domain.OrganizationRoleManager {
			continue
		}
		any = true
		stores, err := s.stores.FindByOrganizationID(ctx, m.OrganizationID)
		if err != nil || len(stores) == 0 {
			continue
		}
		sellers, err := s.sellers.FindByOrganizationID(ctx, m.OrganizationID)
		if err != nil || len(sellers) == 0 {
			continue
		}
		seller := sellers[0]
		for _, sp := range sellers {
			if sp.UserID != nil && *sp.UserID == userID {
				seller = sp
			}
		}
		name := ""
		if org, err := s.orgs.FindByID(ctx, m.OrganizationID); err == nil {
			name = org.DisplayName
		}
		return &Target{OrganizationID: m.OrganizationID, OrganizationName: name, SellerID: seller.ID, StoreID: stores[0].ID}, nil
	}
	if any {
		return nil, ErrNoShop
	}
	return nil, ErrNotSupplier
}

// SavePhoto keeps a photo a seller sent and returns its public address.
func (s *Service) SavePhoto(ctx context.Context, userID string, data []byte) (string, error) {
	mime, err := domain.CheckListingImage(data)
	if err != nil {
		return "", err
	}
	id := domain.NewID()
	if err := s.images.Save(ctx, id, userID, mime, data); err != nil {
		return "", err
	}
	return s.publicURL + "/api/v1/listing-images/" + id, nil
}

// Categories lists the categories an offer can be filed under.
func (s *Service) Categories(ctx context.Context) ([]domain.Category, error) {
	all, err := s.categories.FindActive(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Category
	for _, c := range all {
		if c.ParentID != nil { // the leaves are the useful ones; a parent only groups
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return all, nil
	}
	return out, nil
}

// GuessCategory picks the category whose name shares most words with the offer; nil when nothing fits.
func (s *Service) GuessCategory(ctx context.Context, title, description string) (*domain.Category, error) {
	list, err := s.Categories(ctx)
	if err != nil {
		return nil, err
	}
	words := tokens(title + " " + description)
	var best *domain.Category
	bestScore := 0
	for i := range list {
		score := 0
		for w := range tokens(list[i].Name + " " + list[i].Slug) {
			if len(w) >= 4 && words[w] {
				score += 2
			}
		}
		if score > bestScore {
			best, bestScore = &list[i], score
		}
	}
	return best, nil
}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	fold := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "î", "i", "ï", "i", "ô", "o", "û", "u", "ù", "u", "ç", "c")
	for _, w := range strings.FieldsFunc(fold.Replace(strings.ToLower(s)), func(r rune) bool { return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') }) {
		out[w] = true
		out[strings.TrimSuffix(w, "s")] = true // plurals
	}
	return out
}

// Draft is an offer ready to publish.
type Draft struct {
	Fields
	Photos     []string
	CategoryID string
}

// Publish creates the offer and puts it on sale, as the person themselves would from the site.
func (s *Service) Publish(ctx context.Context, userID string, t *Target, d Draft) (*domain.Listing, error) {
	if d.Title == "" || d.Price <= 0 || (d.Currency != "USD" && d.Currency != "CDF") || d.CategoryID == "" {
		return nil, fmt.Errorf("the offer is incomplete")
	}
	kind := string(domain.ListingTypePhysicalProduct)
	if d.Service {
		kind = string(domain.ListingTypeService)
	}
	// A restaurant's offer (not a service) is a dish: a food listing, put on its menu once published.
	dish := false
	if s.restaurants != nil && !d.Service {
		if _, err := s.restaurants.Get(ctx, t.StoreID); err == nil {
			kind, dish = string(domain.ListingTypeFood), true
		}
	}
	model := string(domain.PricingModelFixed)
	if d.Negotiable {
		model = string(domain.PricingModelNegotiable)
	}
	listing := domain.NewListing(t.OrganizationID, t.SellerID, t.StoreID, d.CategoryID, d.Title, kind, model, d.Currency, d.Price)
	if desc := strings.TrimSpace(d.Description); desc != "" {
		listing.Description = &desc
	}
	var media []*domain.ListingMedia
	for i, url := range d.Photos {
		m := domain.NewListingMedia("", domain.MediaTypeImage, url)
		m.Primary, m.SortOrder = i == 0, i
		media = append(media, m)
	}
	availability := domain.NewListingAvailability("", domain.AvailabilityStatusInStock)
	if d.Quantity > 0 {
		q := d.Quantity
		availability.Quantity = &q
	}
	if err := s.listings.CreateListing(ctx, userID, listing, nil, media, availability, nil); err != nil {
		return nil, err
	}
	if err := s.listings.PublishListing(ctx, userID, listing.ID); err != nil {
		return listing, err // saved as a draft: the seller finds it in the business space
	}
	if dish {
		// On the menu without a section or options: the restaurant arranges those in its console.
		if err := s.restaurants.SaveDish(ctx, domain.Dish{ListingID: listing.ID, StoreID: t.StoreID, Available: true}); err != nil {
			return listing, fmt.Errorf("published, but not added to the menu: %w", err)
		}
	}
	return listing, nil
}
