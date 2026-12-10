// Package automation runs the rules people and businesses switch on: price alerts, low stock, the daily menu reset.
package automation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Members says who may act for a business.
type Members interface {
	CanManage(ctx context.Context, organizationID, userID string) bool
}

// Stores finds a restaurant's organization.
type Stores interface {
	Get(ctx context.Context, storeID string) (*domain.Restaurant, error)
}

// Message is what a rule has to tell its owner.
type Message struct {
	UserID string
	Text   string
}

// Service creates and runs automations.
type Service struct {
	repo    domain.AutomationRepository
	members Members
	stores  Stores
	webURL  string
	now     func() time.Time
	loc     *time.Location
	every   time.Duration // how often a rule is looked at
}

// New creates the service; webURL is where a person manages their rules.
func New(repo domain.AutomationRepository, members Members, stores Stores, webURL string) *Service {
	return &Service{repo: repo, members: members, stores: stores, webURL: strings.TrimRight(webURL, "/"), now: time.Now,
		loc: domain.RestaurantLocation(), every: 5 * time.Minute}
}

func invalid(why string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidAutomation, why) }

// Words splits a search into the words an offer must contain.
func Words(query string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(query)) {
		w = strings.Trim(w, ".,;:!?«»\"'()")
		switch w {
		case "", "de", "du", "des", "la", "le", "les", "un", "une", "à", "a", "en", "pour", "the", "of":
			continue
		}
		out = append(out, w)
		if len(out) == 6 {
			break
		}
	}
	return out
}

// Create validates and stores a rule.
func (s *Service) Create(ctx context.Context, userID string, a domain.Automation) (*domain.Automation, error) {
	if userID == "" {
		return nil, domain.ErrInsufficientPermissions
	}
	mine, err := s.repo.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(mine) >= domain.MaxAutomations {
		return nil, invalid(fmt.Sprintf("at most %d automations", domain.MaxAutomations))
	}
	p := a.Params
	clean := domain.Automation{ID: domain.NewID(), UserID: userID, Kind: a.Kind, Active: true, CreatedAt: s.now()}
	switch a.Kind {
	case domain.AutomationPriceAlert:
		query := strings.TrimSpace(p.Query)
		currency := strings.ToUpper(strings.TrimSpace(p.Currency))
		if len([]rune(query)) < 2 || len([]rune(query)) > 60 || len(Words(query)) == 0 {
			return nil, invalid("say what you are looking for (2 to 60 characters)")
		}
		if p.MaxMinor <= 0 || (currency != "USD" && currency != "CDF") {
			return nil, invalid("give the highest price, in USD or CDF")
		}
		clean.Params = domain.AutomationParams{Query: query, MaxMinor: p.MaxMinor, Currency: currency}
	case domain.AutomationStockAlert:
		if !s.members.CanManage(ctx, a.OrganizationID, userID) {
			return nil, domain.ErrInsufficientPermissions
		}
		if p.Threshold < 0 || p.Threshold > 100000 {
			return nil, invalid("the threshold is between 0 and 100000")
		}
		clean.OrganizationID, clean.Params = a.OrganizationID, domain.AutomationParams{Threshold: p.Threshold}
	case domain.AutomationMenuReset:
		r, err := s.stores.Get(ctx, p.StoreID)
		if err != nil {
			return nil, err
		}
		if !s.members.CanManage(ctx, r.OrganizationID, userID) {
			return nil, domain.ErrInsufficientPermissions
		}
		if p.Hour < 0 || p.Hour > 23 {
			return nil, invalid("the hour is between 0 and 23")
		}
		clean.OrganizationID, clean.Params = r.OrganizationID, domain.AutomationParams{StoreID: p.StoreID, Hour: p.Hour}
		// Switched on after today's hour: it starts tomorrow, not at once.
		if now := s.now().In(s.loc); now.Hour() >= p.Hour {
			clean.State.LastDay = now.Format("2006-01-02")
		}
	default:
		return nil, invalid("unknown kind")
	}
	if err := s.repo.Create(ctx, &clean); err != nil {
		return nil, err
	}
	return &clean, nil
}

// Mine lists the person's rules.
func (s *Service) Mine(ctx context.Context, userID string) ([]domain.Automation, error) {
	return s.repo.ByUser(ctx, userID)
}

func (s *Service) own(ctx context.Context, userID, id string) (*domain.Automation, error) {
	a, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.UserID != userID {
		return nil, domain.ErrAutomationNotFound // never confirm that someone else's rule exists
	}
	return a, nil
}

// SetActive pauses or resumes a rule.
func (s *Service) SetActive(ctx context.Context, userID, id string, active bool) error {
	if _, err := s.own(ctx, userID, id); err != nil {
		return err
	}
	return s.repo.SetActive(ctx, id, active)
}

// Delete removes a rule.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.own(ctx, userID, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// Run looks at the rules that are due and calls tell for what each has to say. A message that cannot be told leaves the
// rule's memory unchanged, so it is said at a later run.
func (s *Service) Run(ctx context.Context, tell func(context.Context, Message) error) (int, error) {
	now := s.now()
	due, err := s.repo.Due(ctx, now.Add(-s.every), 200)
	if err != nil {
		return 0, err
	}
	told := 0
	for _, a := range due {
		state, text, err := s.evaluate(ctx, a, now)
		if err != nil {
			_ = s.repo.Ran(ctx, a.ID, a.State, now, false)
			continue
		}
		if text != "" {
			// A rule whose owner lost the right to the business says nothing more.
			if a.OrganizationID != "" && !s.members.CanManage(ctx, a.OrganizationID, a.UserID) {
				_ = s.repo.SetActive(ctx, a.ID, false)
				continue
			}
			if err := tell(ctx, Message{UserID: a.UserID, Text: text}); err != nil {
				_ = s.repo.Ran(ctx, a.ID, a.State, now, false)
				continue
			}
			told++
		}
		if err := s.repo.Ran(ctx, a.ID, state, now, text != ""); err != nil {
			return told, err
		}
	}
	return told, nil
}

const (
	maxRemembered = 200
	maxShown      = 3
)

func money(minor int64, currency string) string {
	if minor%100 == 0 {
		return fmt.Sprintf("%d %s", minor/100, currency)
	}
	return fmt.Sprintf("%d,%02d %s", minor/100, minor%100, currency)
}

// evaluate returns the rule's new memory and what to say ("" for nothing).
func (s *Service) evaluate(ctx context.Context, a domain.Automation, now time.Time) (domain.AutomationState, string, error) {
	switch a.Kind {
	case domain.AutomationPriceAlert:
		found, err := s.repo.OffersUnder(ctx, Words(a.Params.Query), a.Params.Currency, a.Params.MaxMinor, a.UserID, 50)
		if err != nil {
			return a.State, "", err
		}
		known := map[string]bool{}
		for _, id := range a.State.Told {
			known[id] = true
		}
		var lines []string
		state := a.State
		fresh := 0
		for _, o := range found {
			if known[o.ListingID] {
				continue
			}
			fresh++
			state.Told = append(state.Told, o.ListingID)
			if len(lines) < maxShown {
				lines = append(lines, fmt.Sprintf("• %s — %s", o.Title, money(o.PriceMin, o.Currency)))
			}
		}
		if fresh == 0 {
			return a.State, "", nil
		}
		if len(state.Told) > maxRemembered {
			state.Told = state.Told[len(state.Told)-maxRemembered:]
		}
		text := fmt.Sprintf("🔔 Alerte « %s » à moins de %s : %d offre(s).\n%s", a.Params.Query, money(a.Params.MaxMinor, a.Params.Currency), fresh, strings.Join(lines, "\n"))
		// Writing an offer's name back finds it in the conversation; the page manages the alerts.
		text += "\nÉcrivez le nom d’une offre pour la voir et l’acheter."
		if s.webURL != "" {
			text += "\nGérer vos alertes : " + s.webURL + "/automations"
		}
		return state, text, nil
	case domain.AutomationStockAlert:
		low, err := s.repo.LowStock(ctx, a.OrganizationID, a.Params.Threshold)
		if err != nil {
			return a.State, "", err
		}
		known := map[string]bool{}
		for _, id := range a.State.Told {
			known[id] = true
		}
		// Only what is low now is remembered: once restocked, an offer can be announced again.
		state := domain.AutomationState{}
		var lines []string
		fresh := 0
		for _, l := range low {
			state.Told = append(state.Told, l.ListingID)
			if l.Remaining <= 0 {
				if _, err := s.repo.SoldOutDish(ctx, l.ListingID); err != nil {
					return a.State, "", err
				}
			}
			if known[l.ListingID] {
				continue
			}
			fresh++
			if len(lines) < 8 {
				lines = append(lines, fmt.Sprintf("• %s : %d", l.Title, max(l.Remaining, 0)))
			}
		}
		if fresh == 0 {
			return state, "", nil
		}
		return state, fmt.Sprintf("📦 Stock bas (%d ou moins) :\n%s", a.Params.Threshold, strings.Join(lines, "\n")), nil
	case domain.AutomationMenuReset:
		local := now.In(s.loc)
		day := local.Format("2006-01-02")
		if local.Hour() < a.Params.Hour || a.State.LastDay == day {
			return a.State, "", nil
		}
		n, err := s.repo.RestoreMenu(ctx, a.Params.StoreID)
		if err != nil {
			return a.State, "", err
		}
		state := domain.AutomationState{LastDay: day}
		if n == 0 {
			return state, "", nil
		}
		return state, fmt.Sprintf("🍽️ %d plat(s) remis en vente pour aujourd’hui.", n), nil
	}
	return a.State, "", nil
}
