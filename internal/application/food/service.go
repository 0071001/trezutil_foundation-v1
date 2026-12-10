// Package food is the restaurant side of food ordering: profiles, opening hours, menus, the administrator's validation
// and "near me". See docs/architecture/FOOD_ORDERING.md.
package food

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// ErrNotReady is returned when a restaurant asks for review without what customers need.
var ErrNotReady = errors.New("restaurant is not ready for review")

// Members says who may act for a restaurant's organization, and who is platform staff (same rule as deliveries).
type Members interface {
	CanManage(ctx context.Context, organizationID, userID string) bool
	IsStaff(ctx context.Context, userID string) bool
}

// Service manages restaurants.
type Service struct {
	repo    domain.RestaurantRepository
	members Members
	now     func() time.Time
	loc     *time.Location
}

// New creates the service.
func New(repo domain.RestaurantRepository, members Members) *Service {
	return &Service{repo: repo, members: members, now: time.Now, loc: domain.RestaurantLocation()}
}

// ---------------------------------------------------------------- the restaurant's own profile

// SaveProfile creates or updates the restaurant of a store. A new restaurant is a draft until an administrator
// approves it; the repository refuses a store of another organization.
func (s *Service) SaveProfile(ctx context.Context, actorID string, r domain.Restaurant) (*domain.Restaurant, error) {
	if !s.members.CanManage(ctx, r.OrganizationID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	r.Cuisines = domain.NormalizeCuisines(r.Cuisines)
	r.Currency = strings.ToUpper(strings.TrimSpace(r.Currency))
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Upsert(ctx, &r); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, r.StoreID)
}

// own loads a restaurant the actor may manage.
func (s *Service) own(ctx context.Context, actorID, storeID string) (*domain.Restaurant, error) {
	r, err := s.repo.Get(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if !s.members.CanManage(ctx, r.OrganizationID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return r, nil
}

// SetHours replaces the weekly opening windows.
func (s *Service) SetHours(ctx context.Context, actorID, storeID string, windows []domain.OpeningWindow) error {
	if _, err := s.own(ctx, actorID, storeID); err != nil {
		return err
	}
	if len(windows) > 28 {
		return fmt.Errorf("%w: at most 28 opening windows", domain.ErrInvalidRestaurant)
	}
	for _, w := range windows {
		if err := w.Validate(); err != nil {
			return err
		}
	}
	domain.SortWindows(windows)
	return s.repo.ReplaceHours(ctx, storeID, windows)
}

var dayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// SetClosures replaces the exceptional closing days.
func (s *Service) SetClosures(ctx context.Context, actorID, storeID string, days []string) error {
	if _, err := s.own(ctx, actorID, storeID); err != nil {
		return err
	}
	if len(days) > 60 {
		return fmt.Errorf("%w: at most 60 closing days", domain.ErrInvalidRestaurant)
	}
	for _, d := range days {
		if _, err := time.Parse("2006-01-02", d); err != nil || !dayPattern.MatchString(d) {
			return fmt.Errorf("%w: closing day %q must be a date (YYYY-MM-DD)", domain.ErrInvalidRestaurant, d)
		}
	}
	return s.repo.ReplaceClosures(ctx, storeID, days)
}

// SetAccepting is the "pause orders" switch.
func (s *Service) SetAccepting(ctx context.Context, actorID, storeID string, accepting bool) error {
	if _, err := s.own(ctx, actorID, storeID); err != nil {
		return err
	}
	return s.repo.SetAccepting(ctx, storeID, accepting)
}

// Mine lists the restaurants of an organization the actor manages.
func (s *Service) Mine(ctx context.Context, actorID, organizationID string) ([]domain.Restaurant, error) {
	if !s.members.CanManage(ctx, organizationID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.ByOrganization(ctx, organizationID)
}

// SubmitForReview sends a draft to the administrators once it has a location, opening hours and at least one dish
// customers could order.
func (s *Service) SubmitForReview(ctx context.Context, actorID, storeID string) error {
	r, err := s.own(ctx, actorID, storeID)
	if err != nil {
		return err
	}
	if r.Status != domain.RestaurantDraft {
		return fmt.Errorf("%w: only a draft can be submitted (current: %s)", ErrNotReady, r.Status)
	}
	var missing []string
	if !r.HasLocation() {
		missing = append(missing, "location")
	}
	hours, err := s.repo.Hours(ctx, []string{storeID})
	if err != nil {
		return err
	}
	if len(hours[storeID]) == 0 {
		missing = append(missing, "opening hours")
	}
	dishes, err := s.repo.Dishes(ctx, storeID)
	if err != nil {
		return err
	}
	orderable := false
	for _, d := range dishes {
		orderable = orderable || d.Orderable()
	}
	if !orderable {
		missing = append(missing, "a published dish")
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: missing %s", ErrNotReady, strings.Join(missing, ", "))
	}
	return s.repo.SetStatus(ctx, storeID, domain.RestaurantPendingReview, "")
}

// ---------------------------------------------------------------- administrator

// Decision is what an administrator does with a restaurant.
type Decision string

const (
	Approve Decision = "approve"
	Refuse  Decision = "refuse"  // back to draft, with the reason
	Suspend Decision = "suspend" // off the platform, with the reason
)

// Decide applies an administrator's decision.
func (s *Service) Decide(ctx context.Context, actorID, storeID string, d Decision, note string) error {
	if !s.members.IsStaff(ctx, actorID) {
		return domain.ErrInsufficientPermissions
	}
	r, err := s.repo.Get(ctx, storeID)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 300 {
		return fmt.Errorf("%w: the reason is at most 300 characters", domain.ErrInvalidRestaurant)
	}
	var to domain.RestaurantStatus
	switch {
	case d == Approve && (r.Status == domain.RestaurantPendingReview || r.Status == domain.RestaurantSuspended):
		to = domain.RestaurantApproved
		note = ""
	case d == Refuse && r.Status == domain.RestaurantPendingReview && note != "":
		to = domain.RestaurantDraft
	case d == Suspend && r.Status == domain.RestaurantApproved && note != "":
		to = domain.RestaurantSuspended
	default:
		return fmt.Errorf("%w: cannot %s a restaurant that is %s (a reason is needed to refuse or suspend)", domain.ErrInvalidRestaurant, d, r.Status)
	}
	return s.repo.SetStatus(ctx, storeID, to, note)
}

// Pending lists the restaurants waiting for validation.
func (s *Service) Pending(ctx context.Context, actorID string) ([]domain.Restaurant, error) {
	if !s.members.IsStaff(ctx, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.PendingReview(ctx)
}

// ---------------------------------------------------------------- menu

// SaveSection creates (empty id) or renames a menu section.
func (s *Service) SaveSection(ctx context.Context, actorID string, m domain.MenuSection) (*domain.MenuSection, error) {
	if _, err := s.own(ctx, actorID, m.StoreID); err != nil {
		return nil, err
	}
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" || len([]rune(m.Name)) > 80 {
		return nil, fmt.Errorf("%w: a section name is 1 to 80 characters", domain.ErrInvalidRestaurant)
	}
	if m.ID == "" {
		m.ID = domain.NewID()
	}
	if err := s.repo.SaveSection(ctx, m); err != nil {
		return nil, err
	}
	return &m, nil
}

// DeleteSection removes a section; its dishes stay on the menu without one.
func (s *Service) DeleteSection(ctx context.Context, actorID, storeID, id string) error {
	if _, err := s.own(ctx, actorID, storeID); err != nil {
		return err
	}
	return s.repo.DeleteSection(ctx, storeID, id)
}

// SaveDish puts a food listing of the store on the menu with its options. Ids of new groups and options are made here.
func (s *Service) SaveDish(ctx context.Context, actorID string, d domain.Dish) error {
	if _, err := s.own(ctx, actorID, d.StoreID); err != nil {
		return err
	}
	if len(d.Groups) > 10 || len(d.Allergens) > 20 || d.PrepMinutes < 0 || d.PrepMinutes > 240 {
		return fmt.Errorf("%w: too many option groups or allergens, or an invalid preparation time", domain.ErrInvalidRestaurant)
	}
	for i := range d.Groups {
		g := &d.Groups[i]
		g.ID, g.Name = domain.NewID(), strings.TrimSpace(g.Name)
		if len(g.Options) > 30 || len([]rune(g.Name)) > 60 {
			return fmt.Errorf("%w: group %q", domain.ErrInvalidOptions, g.Name)
		}
		for j := range g.Options {
			o := &g.Options[j]
			o.ID, o.Name = domain.NewID(), strings.TrimSpace(o.Name)
			if len([]rune(o.Name)) > 60 {
				return fmt.Errorf("%w: option %q", domain.ErrInvalidOptions, o.Name)
			}
		}
		if err := g.Validate(); err != nil {
			return err
		}
	}
	return s.repo.SaveDish(ctx, d)
}

// SetDishAvailable is the "sold out" switch.
func (s *Service) SetDishAvailable(ctx context.Context, actorID, storeID, listingID string, available bool) error {
	if _, err := s.own(ctx, actorID, storeID); err != nil {
		return err
	}
	return s.repo.SetDishAvailable(ctx, storeID, listingID, available)
}

// Management is the restaurant's own view: its profile whatever its status, every dish (published or not), and its
// schedule.
type Management struct {
	Restaurant domain.Restaurant
	Hours      []domain.OpeningWindow
	Closures   []string
	Sections   []domain.MenuSection
	Dishes     []domain.Dish
}

// Manage returns the owner's view of a restaurant.
func (s *Service) Manage(ctx context.Context, actorID, storeID string) (*Management, error) {
	r, err := s.own(ctx, actorID, storeID)
	if err != nil {
		return nil, err
	}
	hours, closures, err := s.schedule(ctx, []string{storeID}, s.now())
	if err != nil {
		return nil, err
	}
	sections, err := s.repo.Sections(ctx, storeID)
	if err != nil {
		return nil, err
	}
	dishes, err := s.repo.Dishes(ctx, storeID)
	if err != nil {
		return nil, err
	}
	return &Management{Restaurant: *r, Hours: hours[storeID], Closures: closures[storeID], Sections: sections, Dishes: dishes}, nil
}

// ---------------------------------------------------------------- what customers see

// Card is a restaurant in a list.
type Card struct {
	Restaurant  domain.Restaurant
	Km          float64
	State       domain.NotOrderable // empty: orders are taken now
	NextOpening *time.Time          // set when closed and it will open within a week
}

// Nearby lists approved restaurants around a point: those taking orders first, then the others (closed or paused, with
// their next opening), each group nearest first. The point is only used for this search.
func (s *Service) Nearby(ctx context.Context, q domain.NearbyQuery) ([]Card, error) {
	q, err := q.Normalize()
	if err != nil {
		return nil, err
	}
	// More than asked for, because closed restaurants may be filtered out afterwards.
	found, err := s.repo.Near(ctx, q.Latitude, q.Longitude, q.RadiusKm, q.Cuisine, 200)
	if err != nil || len(found) == 0 {
		return []Card{}, err
	}
	ids := make([]string, len(found))
	for i, f := range found {
		ids[i] = f.Restaurant.StoreID
	}
	now := s.now()
	hours, closures, err := s.schedule(ctx, ids, now)
	if err != nil {
		return nil, err
	}
	cards := make([]Card, 0, len(found))
	for _, f := range found {
		c := s.card(f.Restaurant, hours[f.Restaurant.StoreID], closures[f.Restaurant.StoreID], now)
		c.Km = f.Km
		if q.OpenOnly && c.State != domain.OrderableNow {
			continue
		}
		cards = append(cards, c)
	}
	sort.SliceStable(cards, func(i, j int) bool {
		oi, oj := cards[i].State == domain.OrderableNow, cards[j].State == domain.OrderableNow
		if oi != oj {
			return oi
		}
		return cards[i].Km < cards[j].Km
	})
	if len(cards) > q.Limit {
		cards = cards[:q.Limit]
	}
	return cards, nil
}

func (s *Service) schedule(ctx context.Context, ids []string, now time.Time) (map[string][]domain.OpeningWindow, map[string][]string, error) {
	hours, err := s.repo.Hours(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	// From yesterday: a night window started yesterday may still be running.
	closures, err := s.repo.Closures(ctx, ids, now.In(s.loc).AddDate(0, 0, -1).Format("2006-01-02"))
	if err != nil {
		return nil, nil, err
	}
	return hours, closures, nil
}

func (s *Service) card(r domain.Restaurant, hours []domain.OpeningWindow, closures []string, now time.Time) Card {
	state := domain.RestaurantState{Status: r.Status, Accepting: r.Accepting, Windows: hours, Closures: closures}
	c := Card{Restaurant: r, State: state.CanTakeOrders(now, s.loc)}
	if c.State == domain.ClosedNow {
		if next, ok := domain.NextOpening(hours, closures, now, s.loc); ok {
			c.NextOpening = &next
		}
	}
	return c
}

// Menu is a restaurant page as customers see it.
type Menu struct {
	Card     Card
	Hours    []domain.OpeningWindow
	Sections []domain.MenuSection
	Dishes   []domain.Dish // published only; sold-out ones are listed and marked
}

// Menu returns an approved restaurant's page. An unapproved or suspended restaurant does not exist for the public.
func (s *Service) Menu(ctx context.Context, storeID string) (*Menu, error) {
	r, err := s.repo.Get(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if r.Status != domain.RestaurantApproved {
		return nil, domain.ErrRestaurantNotFound
	}
	now := s.now()
	hours, closures, err := s.schedule(ctx, []string{storeID}, now)
	if err != nil {
		return nil, err
	}
	sections, err := s.repo.Sections(ctx, storeID)
	if err != nil {
		return nil, err
	}
	all, err := s.repo.Dishes(ctx, storeID)
	if err != nil {
		return nil, err
	}
	dishes := make([]domain.Dish, 0, len(all))
	for _, d := range all {
		if d.Published {
			dishes = append(dishes, d)
		}
	}
	return &Menu{Card: s.card(*r, hours[storeID], closures[storeID], now), Hours: hours[storeID], Sections: sections, Dishes: dishes}, nil
}
