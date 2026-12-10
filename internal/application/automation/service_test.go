package automation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

type memRepo struct {
	rules    map[string]*domain.Automation
	lastRun  map[string]time.Time
	offers   []domain.OfferMatch
	stock    []domain.StockLevel
	soldOut  []string
	restored int
}

func newMem() *memRepo {
	return &memRepo{rules: map[string]*domain.Automation{}, lastRun: map[string]time.Time{}}
}

func (m *memRepo) Create(_ context.Context, a *domain.Automation) error {
	cp := *a
	m.rules[a.ID] = &cp
	return nil
}
func (m *memRepo) Get(_ context.Context, id string) (*domain.Automation, error) {
	if a, ok := m.rules[id]; ok {
		cp := *a
		return &cp, nil
	}
	return nil, domain.ErrAutomationNotFound
}
func (m *memRepo) ByUser(_ context.Context, u string) ([]domain.Automation, error) {
	var out []domain.Automation
	for _, a := range m.rules {
		if a.UserID == u {
			out = append(out, *a)
		}
	}
	return out, nil
}
func (m *memRepo) SetActive(_ context.Context, id string, on bool) error {
	m.rules[id].Active = on
	return nil
}
func (m *memRepo) Delete(_ context.Context, id string) error { delete(m.rules, id); return nil }
func (m *memRepo) Due(_ context.Context, before time.Time, _ int) ([]domain.Automation, error) {
	var out []domain.Automation
	for id, a := range m.rules {
		if a.Active && (m.lastRun[id].IsZero() || m.lastRun[id].Before(before)) {
			out = append(out, *a)
		}
	}
	return out, nil
}
func (m *memRepo) Ran(_ context.Context, id string, st domain.AutomationState, at time.Time, _ bool) error {
	m.rules[id].State = st
	m.lastRun[id] = at
	return nil
}
func (m *memRepo) OffersUnder(context.Context, []string, string, int64, string, int) ([]domain.OfferMatch, error) {
	return m.offers, nil
}
func (m *memRepo) LowStock(context.Context, string, int) ([]domain.StockLevel, error) {
	return m.stock, nil
}
func (m *memRepo) SoldOutDish(_ context.Context, id string) (bool, error) {
	m.soldOut = append(m.soldOut, id)
	return true, nil
}
func (m *memRepo) RestoreMenu(context.Context, string) (int, error) { m.restored++; return 3, nil }

type team map[string]string

func (t team) CanManage(_ context.Context, org, user string) bool { return t[user] == org }

type shops struct{}

func (shops) Get(_ context.Context, id string) (*domain.Restaurant, error) {
	return &domain.Restaurant{StoreID: id, OrganizationID: "org"}, nil
}

func fixture(repo *memRepo, members team) (*Service, *time.Time, *[]Message) {
	svc := New(repo, members, shops{}, "https://trezutil.test")
	now := time.Date(2026, 12, 10, 5, 0, 0, 0, svc.loc)
	svc.now = func() time.Time { return now }
	var sent []Message
	return svc, &now, &sent
}

func run(t *testing.T, svc *Service, sent *[]Message) {
	t.Helper()
	if _, err := svc.Run(context.Background(), func(_ context.Context, m Message) error { *sent = append(*sent, m); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestAPriceAlertSaysEachOfferOnce(t *testing.T) {
	repo := newMem()
	svc, now, sent := fixture(repo, team{})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "buyer", domain.Automation{Kind: domain.AutomationPriceAlert, Params: domain.AutomationParams{Query: "ciment", MaxMinor: 1000, Currency: "usd"}}); err != nil {
		t.Fatal(err)
	}
	run(t, svc, sent)
	if len(*sent) != 0 {
		t.Fatalf("nothing found, nothing said: %v", *sent)
	}
	repo.offers = []domain.OfferMatch{{ListingID: "l1", Title: "Ciment Lafarge", PriceMin: 950, Currency: "USD"}}
	*now = now.Add(10 * time.Minute)
	run(t, svc, sent)
	if len(*sent) != 1 || (*sent)[0].UserID != "buyer" || !strings.Contains((*sent)[0].Text, "Ciment Lafarge — 9,50 USD") {
		t.Fatalf("alert: %+v", *sent)
	}
	*now = now.Add(10 * time.Minute)
	run(t, svc, sent)
	if len(*sent) != 1 {
		t.Fatalf("the same offer was announced twice: %+v", *sent)
	}
}

func TestAMessageThatCannotBeSentIsSaidLater(t *testing.T) {
	repo := newMem()
	svc, now, sent := fixture(repo, team{})
	ctx := context.Background()
	_, _ = svc.Create(ctx, "buyer", domain.Automation{Kind: domain.AutomationPriceAlert, Params: domain.AutomationParams{Query: "ciment", MaxMinor: 1000, Currency: "USD"}})
	repo.offers = []domain.OfferMatch{{ListingID: "l1", Title: "Ciment", PriceMin: 900, Currency: "USD"}}
	if _, err := svc.Run(ctx, func(context.Context, Message) error { return errors.New("outside the window") }); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(10 * time.Minute)
	run(t, svc, sent)
	if len(*sent) != 1 {
		t.Fatalf("the offer was forgotten: %+v", *sent)
	}
}

func TestStockAlertMarksAnEmptyDishSoldOutAndSpeaksAgainAfterRestock(t *testing.T) {
	repo := newMem()
	svc, now, sent := fixture(repo, team{"owner": "org"})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "stranger", domain.Automation{Kind: domain.AutomationStockAlert, OrganizationID: "org"}); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("a stranger watched the stock: %v", err)
	}
	if _, err := svc.Create(ctx, "owner", domain.Automation{Kind: domain.AutomationStockAlert, OrganizationID: "org", Params: domain.AutomationParams{Threshold: 5}}); err != nil {
		t.Fatal(err)
	}
	repo.stock = []domain.StockLevel{{ListingID: "a", Title: "Jus", Remaining: 0}, {ListingID: "b", Title: "Riz", Remaining: 3}}
	run(t, svc, sent)
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Text, "• Jus : 0") || len(repo.soldOut) != 1 || repo.soldOut[0] != "a" {
		t.Fatalf("%+v sold out %v", *sent, repo.soldOut)
	}
	repo.stock = nil // restocked
	*now = now.Add(10 * time.Minute)
	run(t, svc, sent)
	repo.stock = []domain.StockLevel{{ListingID: "b", Title: "Riz", Remaining: 2}}
	*now = now.Add(10 * time.Minute)
	run(t, svc, sent)
	if len(*sent) != 2 {
		t.Fatalf("low again must be said again: %+v", *sent)
	}
}

func TestTheMenuResetRunsOnceADayAfterItsHour(t *testing.T) {
	repo := newMem()
	svc, now, sent := fixture(repo, team{"owner": "org"}) // 05:00
	if _, err := svc.Create(context.Background(), "owner", domain.Automation{Kind: domain.AutomationMenuReset, Params: domain.AutomationParams{StoreID: "s1", Hour: 6}}); err != nil {
		t.Fatal(err)
	}
	run(t, svc, sent)
	if repo.restored != 0 {
		t.Fatal("before the hour")
	}
	*now = now.Add(90 * time.Minute) // 06:30
	run(t, svc, sent)
	*now = now.Add(time.Hour)
	run(t, svc, sent)
	if repo.restored != 1 || len(*sent) != 1 {
		t.Fatalf("once a day: restored %d, told %d", repo.restored, len(*sent))
	}
	*now = now.Add(24 * time.Hour)
	run(t, svc, sent)
	if repo.restored != 2 {
		t.Fatalf("the next day: %d", repo.restored)
	}
}

func TestARuleStopsWhenItsOwnerLeavesTheBusinessAndOthersCannotTouchIt(t *testing.T) {
	repo := newMem()
	members := team{"owner": "org"}
	svc, _, sent := fixture(repo, members)
	ctx := context.Background()
	a, _ := svc.Create(ctx, "owner", domain.Automation{Kind: domain.AutomationStockAlert, OrganizationID: "org", Params: domain.AutomationParams{Threshold: 1}})
	if err := svc.Delete(ctx, "someone", a.ID); !errors.Is(err, domain.ErrAutomationNotFound) {
		t.Fatalf("another person deleted it: %v", err)
	}
	repo.stock = []domain.StockLevel{{ListingID: "x", Title: "X", Remaining: 0}}
	delete(members, "owner")
	run(t, svc, sent)
	if len(*sent) != 0 || repo.rules[a.ID].Active {
		t.Fatalf("a former member must hear nothing more: %+v", *sent)
	}
}

func TestInvalidRulesAreRefused(t *testing.T) {
	svc, _, _ := fixture(newMem(), team{"owner": "org"})
	ctx := context.Background()
	for name, a := range map[string]domain.Automation{
		"empty query":   {Kind: domain.AutomationPriceAlert, Params: domain.AutomationParams{Query: " ", MaxMinor: 100, Currency: "USD"}},
		"no price":      {Kind: domain.AutomationPriceAlert, Params: domain.AutomationParams{Query: "riz", Currency: "USD"}},
		"odd currency":  {Kind: domain.AutomationPriceAlert, Params: domain.AutomationParams{Query: "riz", MaxMinor: 100, Currency: "EUR"}},
		"bad hour":      {Kind: domain.AutomationMenuReset, Params: domain.AutomationParams{StoreID: "s1", Hour: 24}},
		"unknown kind":  {Kind: "pay_everything"},
	} {
		user := "owner"
		if _, err := svc.Create(ctx, user, a); !errors.Is(err, domain.ErrInvalidAutomation) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
