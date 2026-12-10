package domain

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
)

var (
	ErrRestaurantNotFound = errors.New("restaurant not found")
	ErrInvalidRestaurant  = errors.New("invalid restaurant")
	ErrDishNotFound       = errors.New("dish not found")
)

// Restaurant is a store's restaurant profile. Name, description, address and phone are the store's.
type Restaurant struct {
	StoreID        string
	OrganizationID string
	Name           string
	Description    string
	Address        string
	Status         RestaurantStatus
	Accepting      bool
	Cuisines       []string
	PrepMinutes    int
	MinOrderMinor  int64
	Currency       string
	PickupAllowed  bool
	Latitude       *float64
	Longitude      *float64
	ReviewNote     string
	RatingSum      int64
	RatingCount    int
}

// Rating is the average score, 0 when nobody has rated yet.
func (r Restaurant) Rating() float64 {
	if r.RatingCount == 0 {
		return 0
	}
	return math.Round(float64(r.RatingSum)/float64(r.RatingCount)*10) / 10
}

// HasLocation reports whether the restaurant can appear in "near me".
func (r Restaurant) HasLocation() bool { return r.Latitude != nil && r.Longitude != nil }

// Validate checks the fields a restaurant sets.
func (r Restaurant) Validate() error {
	fail := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalidRestaurant, what) }
	switch {
	case r.StoreID == "" || r.OrganizationID == "":
		return fail("store and organization are required")
	case r.PrepMinutes < 1 || r.PrepMinutes > 240:
		return fail("preparation time must be between 1 and 240 minutes")
	case r.MinOrderMinor < 0:
		return fail("minimum order cannot be negative")
	case len(r.Currency) != 3:
		return fail("currency must be a 3-letter code")
	case len(r.Cuisines) > 8:
		return fail("at most 8 cuisines")
	case (r.Latitude == nil) != (r.Longitude == nil):
		return fail("give both latitude and longitude, or neither")
	case r.HasLocation() && !ValidCoordinates(*r.Latitude, *r.Longitude):
		return fail("coordinates are out of range")
	}
	return nil
}

// NormalizeCuisines lower-cases, trims and removes repeats, so a search by "congolaise" finds "Congolaise ".
func NormalizeCuisines(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, c := range in {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" || len([]rune(c)) > 30 || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

// ValidCoordinates refuses values outside the globe and the (0, 0) point, which is what a failed location reading
// looks like.
func ValidCoordinates(lat, lng float64) bool {
	if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return false
	}
	return lat != 0 || lng != 0
}

// "Near me" bounds.
const (
	DefaultNearbyRadiusKm = 5.0
	MaxNearbyRadiusKm     = 30.0
	MaxNearbyResults      = 50
)

// NearbyQuery asks for restaurants around a point. The point is used for the query only and is never stored.
type NearbyQuery struct {
	Latitude  float64
	Longitude float64
	RadiusKm  float64
	Cuisine   string
	OpenOnly  bool
	Limit     int
}

// Normalize applies defaults and bounds; it fails for a point that is not on the globe.
func (q NearbyQuery) Normalize() (NearbyQuery, error) {
	if !ValidCoordinates(q.Latitude, q.Longitude) {
		return q, fmt.Errorf("%w: a valid position is required", ErrInvalidRestaurant)
	}
	if q.RadiusKm <= 0 {
		q.RadiusKm = DefaultNearbyRadiusKm
	}
	if q.RadiusKm > MaxNearbyRadiusKm {
		q.RadiusKm = MaxNearbyRadiusKm
	}
	if q.Limit <= 0 || q.Limit > MaxNearbyResults {
		q.Limit = 20
	}
	q.Cuisine = strings.ToLower(strings.TrimSpace(q.Cuisine))
	return q, nil
}

// RestaurantDistance is a restaurant with how far it is.
type RestaurantDistance struct {
	Restaurant Restaurant
	Km         float64
}

// MenuSection groups dishes ("Plats", "Boissons").
type MenuSection struct {
	ID      string
	StoreID string
	Name    string
	Sort    int
}

// Dish is a menu entry: a food listing of the store plus the menu's own facts. Title, price and photo come from the
// listing; Published says whether the listing itself is on sale.
type Dish struct {
	ListingID   string
	StoreID     string
	SectionID   string
	Title       string
	Description string
	ImageURL    string
	PriceMinor  int64
	Currency    string
	Published   bool
	Available   bool // false: sold out today
	Allergens   []string
	PrepMinutes int
	Sort        int
	Groups      []OptionGroup
}

// Orderable: on sale and not sold out.
func (d Dish) Orderable() bool { return d.Published && d.Available }

// RestaurantRepository stores restaurant profiles and menus.
type RestaurantRepository interface {
	Get(ctx context.Context, storeID string) (*Restaurant, error)
	Upsert(ctx context.Context, r *Restaurant) error
	SetStatus(ctx context.Context, storeID string, status RestaurantStatus, note string) error
	SetAccepting(ctx context.Context, storeID string, accepting bool) error
	ByOrganization(ctx context.Context, organizationID string) ([]Restaurant, error)
	PendingReview(ctx context.Context) ([]Restaurant, error)
	Hours(ctx context.Context, storeIDs []string) (map[string][]OpeningWindow, error)
	Closures(ctx context.Context, storeIDs []string, fromDay string) (map[string][]string, error)
	ReplaceHours(ctx context.Context, storeID string, windows []OpeningWindow) error
	ReplaceClosures(ctx context.Context, storeID string, days []string) error
	// Near returns approved, located restaurants within the radius, nearest first (at most max).
	Near(ctx context.Context, lat, lng, radiusKm float64, cuisine string, max int) ([]RestaurantDistance, error)
	Sections(ctx context.Context, storeID string) ([]MenuSection, error)
	SaveSection(ctx context.Context, s MenuSection) error
	DeleteSection(ctx context.Context, storeID, id string) error
	Dishes(ctx context.Context, storeID string) ([]Dish, error)
	// SaveDish writes the menu entry of a listing and replaces its option groups. The listing must be a food listing of
	// that store, otherwise ErrDishNotFound.
	SaveDish(ctx context.Context, d Dish) error
	SetDishAvailable(ctx context.Context, storeID, listingID string, available bool) error
}
