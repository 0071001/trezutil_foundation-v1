package domain

import (
	"errors"
	"testing"
	"time"
)

var kin = time.FixedZone("Africa/Kinshasa", 3600)

func at(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, kin) }

// 2026-12-07 is a Monday.
func TestOpenAtWeekdayWindowsAndClosures(t *testing.T) {
	lunchAndDinner := []OpeningWindow{
		{Weekday: time.Monday, Open: 11 * 60, Close: 15 * 60},
		{Weekday: time.Monday, Open: 18 * 60, Close: 23 * 60},
	}
	cases := []struct {
		name string
		when time.Time
		want bool
	}{
		{"just before opening", at(2026, 12, 7, 10, 59), false},
		{"at opening", at(2026, 12, 7, 11, 0), true},
		{"during lunch", at(2026, 12, 7, 14, 59), true},
		{"at closing the minute is closed", at(2026, 12, 7, 15, 0), false},
		{"between services", at(2026, 12, 7, 16, 30), false},
		{"dinner", at(2026, 12, 7, 20, 0), true},
		{"another weekday has no window", at(2026, 12, 8, 12, 0), false},
		{"seen from UTC it is the same instant", at(2026, 12, 7, 12, 0).UTC(), true},
	}
	for _, c := range cases {
		if got := OpenAt(lunchAndDinner, nil, c.when, kin); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if OpenAt(lunchAndDinner, []string{"2026-12-07"}, at(2026, 12, 7, 12, 0), kin) {
		t.Error("a closure day must close the restaurant")
	}
}

func TestOpenAtWindowRunningPastMidnight(t *testing.T) {
	night := []OpeningWindow{{Weekday: time.Friday, Open: 18 * 60, Close: 2 * 60}} // Friday 18:00 -> Saturday 02:00
	if !OpenAt(night, nil, at(2026, 12, 11, 23, 0), kin) { // Friday 23:00
		t.Error("open on Friday night")
	}
	if !OpenAt(night, nil, at(2026, 12, 12, 1, 30), kin) { // Saturday 01:30
		t.Error("still open after midnight")
	}
	if OpenAt(night, nil, at(2026, 12, 12, 2, 0), kin) {
		t.Error("closed at 02:00")
	}
	if OpenAt(night, nil, at(2026, 12, 12, 19, 0), kin) { // Saturday evening has no window
		t.Error("Saturday evening has no window")
	}
	// A closure on Friday cancels the night that starts on Friday, including its after-midnight part.
	if OpenAt(night, []string{"2026-12-11"}, at(2026, 12, 12, 1, 0), kin) {
		t.Error("the closure of Friday must cover the night that begins on Friday")
	}
	// A closure on Saturday does not stop a night that began on Friday.
	if !OpenAt(night, []string{"2026-12-12"}, at(2026, 12, 12, 1, 0), kin) {
		t.Error("a Saturday closure must not cut off Friday's night")
	}
}

func TestNextOpening(t *testing.T) {
	w := []OpeningWindow{{Weekday: time.Monday, Open: 11 * 60, Close: 15 * 60}, {Weekday: time.Tuesday, Open: 9 * 60, Close: 12 * 60}}
	got, ok := NextOpening(w, nil, at(2026, 12, 7, 16, 0), kin) // Monday after lunch
	if !ok || !got.Equal(at(2026, 12, 8, 9, 0)) {
		t.Fatalf("got %v %v, want Tuesday 09:00", got, ok)
	}
	got, ok = NextOpening(w, []string{"2026-12-08"}, at(2026, 12, 7, 16, 0), kin)
	if !ok || !got.Equal(at(2026, 12, 14, 11, 0)) {
		t.Fatalf("with Tuesday closed: got %v %v, want next Monday 11:00", got, ok)
	}
	if _, ok := NextOpening(nil, nil, at(2026, 12, 7, 16, 0), kin); ok {
		t.Error("no windows, no opening")
	}
}

func TestOpeningWindowValidate(t *testing.T) {
	for _, w := range []OpeningWindow{{Weekday: 7, Open: 0, Close: 60}, {Weekday: 1, Open: -1, Close: 60}, {Weekday: 1, Open: 1440, Close: 60}, {Weekday: 1, Open: 600, Close: 600}, {Weekday: 1, Open: 600, Close: 1441}} {
		if !errors.Is(w.Validate(), ErrInvalidOpeningWindow) {
			t.Errorf("%+v accepted", w)
		}
	}
	for _, w := range []OpeningWindow{{Weekday: 1, Open: 0, Close: 1440}, {Weekday: 5, Open: 1080, Close: 120}} {
		if err := w.Validate(); err != nil {
			t.Errorf("%+v refused: %v", w, err)
		}
	}
}

func TestCanTakeOrdersAppliesApprovalPauseThenHours(t *testing.T) {
	open := []OpeningWindow{{Weekday: time.Monday, Open: 0, Close: 1440}}
	when := at(2026, 12, 7, 12, 0)
	cases := []struct {
		state RestaurantState
		want  NotOrderable
	}{
		{RestaurantState{Status: RestaurantApproved, Accepting: true, Windows: open}, OrderableNow},
		{RestaurantState{Status: RestaurantPendingReview, Accepting: true, Windows: open}, NotApproved},
		{RestaurantState{Status: RestaurantSuspended, Accepting: true, Windows: open}, NotApproved},
		{RestaurantState{Status: RestaurantApproved, Accepting: false, Windows: open}, PausedByRestaurant},
		{RestaurantState{Status: RestaurantApproved, Accepting: true, Windows: open, Closures: []string{"2026-12-07"}}, ClosedNow},
		{RestaurantState{Status: RestaurantApproved, Accepting: true}, ClosedNow},
	}
	for i, c := range cases {
		if got := c.state.CanTakeOrders(when, kin); got != c.want {
			t.Errorf("case %d: %q, want %q", i, got, c.want)
		}
	}
}

func pizza() []OptionGroup {
	return []OptionGroup{
		{ID: "size", Name: "Taille", Min: 1, Max: 1, Options: []Option{
			{ID: "s", Name: "Petite", PriceDeltaMinor: 0, Available: true},
			{ID: "l", Name: "Grande", PriceDeltaMinor: 300, Available: true},
			{ID: "xl", Name: "Familiale", PriceDeltaMinor: 700, Available: false},
		}},
		{ID: "extra", Name: "Suppléments", Min: 0, Max: 2, Options: []Option{
			{ID: "cheese", Name: "Fromage", PriceDeltaMinor: 100, Available: true},
			{ID: "egg", Name: "Oeuf", PriceDeltaMinor: 50, Available: true},
			{ID: "ham", Name: "Jambon", PriceDeltaMinor: 150, Available: true},
		}},
	}
}

func TestPriceDishComputesTheUnitPriceFromTheServerSideOptions(t *testing.T) {
	unit, chosen, err := PriceDish(1000, pizza(), []OptionChoice{{GroupID: "size", OptionIDs: []string{"l"}}, {GroupID: "extra", OptionIDs: []string{"cheese", "egg"}}})
	if err != nil || unit != 1000+300+100+50 {
		t.Fatalf("unit %d err %v", unit, err)
	}
	if len(chosen) != 3 || chosen[0].GroupName != "Taille" || chosen[0].Name != "Grande" || chosen[0].PriceDeltaMinor != 300 {
		t.Fatalf("frozen options: %+v", chosen)
	}
	// An optional group may be left out.
	if unit, _, err := PriceDish(1000, pizza(), []OptionChoice{{GroupID: "size", OptionIDs: []string{"s"}}}); err != nil || unit != 1000 {
		t.Fatalf("optional group omitted: %d %v", unit, err)
	}
}

func TestPriceDishRefusesEverythingTheMenuDoesNotAllow(t *testing.T) {
	size := func(id string) OptionChoice { return OptionChoice{GroupID: "size", OptionIDs: []string{id}} }
	cases := map[string][]OptionChoice{
		"required group missing":      {},
		"unknown group":               {size("s"), {GroupID: "sauce", OptionIDs: []string{"x"}}},
		"group chosen twice":          {size("s"), size("l")},
		"unknown option":              {size("gigantic")},
		"unavailable option":          {size("xl")},
		"too many in a group":         {size("s"), {GroupID: "extra", OptionIDs: []string{"cheese", "egg", "ham"}}},
		"same option twice":           {size("s"), {GroupID: "extra", OptionIDs: []string{"cheese", "cheese"}}},
		"two in a single-choice group": {{GroupID: "size", OptionIDs: []string{"s", "l"}}},
		"an option of another group":  {size("cheese")},
	}
	for name, choices := range cases {
		if _, _, err := PriceDish(1000, pizza(), choices); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	if _, _, err := PriceDish(-1, nil, nil); !errors.Is(err, ErrInvalidOptions) {
		t.Error("a negative base price was accepted")
	}
	if _, _, err := PriceDish(MaxUnitPriceMinor+1, nil, nil); !errors.Is(err, ErrInvalidOptions) {
		t.Error("an absurd base price was accepted")
	}
}

func TestOptionGroupValidate(t *testing.T) {
	good := OptionGroup{ID: "g", Name: "Cuisson", Min: 1, Max: 1, Options: []Option{{ID: "a", Name: "Bien cuit", Available: true}}}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]OptionGroup{
		"no name":                 {ID: "g", Min: 0, Max: 1, Options: good.Options},
		"max below min":           {ID: "g", Name: "x", Min: 2, Max: 1, Options: good.Options},
		"max above the options":   {ID: "g", Name: "x", Min: 0, Max: 3, Options: good.Options},
		"no options":              {ID: "g", Name: "x", Min: 0, Max: 1},
		"a negative surcharge":    {ID: "g", Name: "x", Min: 0, Max: 1, Options: []Option{{ID: "a", Name: "a", PriceDeltaMinor: -100, Available: true}}},
		"duplicate option ids":    {ID: "g", Name: "x", Min: 0, Max: 2, Options: []Option{{ID: "a", Name: "a", Available: true}, {ID: "a", Name: "b", Available: true}}},
	}
	for name, g := range bad {
		if !errors.Is(g.Validate(), ErrInvalidOptions) {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFoodLifecycle(t *testing.T) {
	path := []FoodStatus{FoodAwaitingAcceptance, FoodAccepted, FoodPreparing, FoodReady, FoodCompleted}
	for i := 0; i+1 < len(path); i++ {
		if err := CheckFoodTransition(path[i], path[i+1]); err != nil {
			t.Errorf("%s -> %s refused: %v", path[i], path[i+1], err)
		}
	}
	for _, c := range []struct{ from, to FoodStatus }{
		{FoodAwaitingAcceptance, FoodPreparing}, // cannot skip acceptance
		{FoodAwaitingAcceptance, FoodReady},
		{FoodAccepted, FoodReady},
		{FoodPreparing, FoodCancelled}, // food already being made: not a free cancellation
		{FoodReady, FoodAccepted},      // no going back
		{FoodCompleted, FoodReady},
		{FoodRejected, FoodAccepted}, // rejected is final
		{FoodExpired, FoodAccepted},
		{FoodCancelled, FoodAwaitingAcceptance},
	} {
		if !errors.Is(CheckFoodTransition(c.from, c.to), ErrInvalidFoodStatus) {
			t.Errorf("%s -> %s was allowed", c.from, c.to)
		}
	}
	for _, s := range []FoodStatus{FoodRejected, FoodExpired, FoodCancelled} {
		if !s.RefundsThePayment() || !s.Terminal() {
			t.Errorf("%s must refund and be final", s)
		}
	}
	for _, s := range []FoodStatus{FoodAwaitingAcceptance, FoodAccepted, FoodPreparing, FoodReady} {
		if s.RefundsThePayment() || s.Terminal() {
			t.Errorf("%s must be open and not refund", s)
		}
	}
	if !FoodCompleted.Terminal() || FoodCompleted.RefundsThePayment() {
		t.Error("completed is final and keeps the payment")
	}
}

func TestMinimumOrderAndAcceptDeadline(t *testing.T) {
	if !MinimumOrderMet(1500, 1500) || MinimumOrderMet(1499, 1500) || !MinimumOrderMet(0, 0) {
		t.Error("minimum order rule")
	}
	paid := at(2026, 12, 7, 12, 0)
	if got := AcceptDeadline(paid, 5*time.Minute); !got.Equal(at(2026, 12, 7, 12, 5)) {
		t.Errorf("deadline %v", got)
	}
}
