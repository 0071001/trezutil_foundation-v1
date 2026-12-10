package domain

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// Food ordering: the pure rules (opening hours, dish options priced on the server, the order's lifecycle).
// Storage and HTTP live elsewhere; see docs/architecture/FOOD_ORDERING.md.

// RestaurantTimezone is where restaurants' opening hours are read: Kinshasa, UTC+1 all year.
const RestaurantTimezone = "Africa/Kinshasa"

// RestaurantLocation returns the restaurants' time zone. If the system has no time zone database it falls back to a
// fixed UTC+1, which is the same thing for Kinshasa (no daylight saving).
func RestaurantLocation() *time.Location {
	if loc, err := time.LoadLocation(RestaurantTimezone); err == nil {
		return loc
	}
	return time.FixedZone(RestaurantTimezone, 3600)
}

var (
	ErrInvalidOpeningWindow = errors.New("invalid opening window")
	ErrInvalidOptions       = errors.New("invalid dish options")
	ErrInvalidFoodStatus    = errors.New("invalid food order transition")
)

// OpeningWindow is one period a restaurant is open on a weekday, in minutes from local midnight. A window whose Close is
// not after its Open runs past midnight into the next day (18:00 -> 02:00 is Open 1080, Close 120).
type OpeningWindow struct {
	Weekday time.Weekday
	Open    int
	Close   int
}

func (w OpeningWindow) Validate() error {
	if w.Weekday < time.Sunday || w.Weekday > time.Saturday || w.Open < 0 || w.Open >= 1440 || w.Close < 0 || w.Close > 1440 || w.Open == w.Close {
		return fmt.Errorf("%w: %d %d-%d", ErrInvalidOpeningWindow, w.Weekday, w.Open, w.Close)
	}
	return nil
}

func (w OpeningWindow) length() time.Duration {
	if w.Close > w.Open {
		return time.Duration(w.Close-w.Open) * time.Minute
	}
	return time.Duration(1440-w.Open+w.Close) * time.Minute
}

// startOn is when this window starts on the local calendar day that begins at midnight.
func (w OpeningWindow) startOn(midnight time.Time) time.Time {
	return midnight.Add(time.Duration(w.Open) * time.Minute)
}

// OpenAt reports whether the restaurant is open at the given instant. closures are local dates ("2026-12-25") on which
// windows that START that day do not apply (a night window that began the evening before still runs).
func OpenAt(windows []OpeningWindow, closures []string, at time.Time, loc *time.Location) bool {
	at = at.In(loc)
	for _, dayOffset := range []int{0, -1} { // today's windows, and last night's that run past midnight
		midnight := localMidnight(at, dayOffset, loc)
		if containsDate(closures, midnight.Format("2006-01-02")) {
			continue
		}
		for _, w := range windows {
			if w.Weekday != midnight.Weekday() {
				continue
			}
			start := w.startOn(midnight)
			if !at.Before(start) && at.Before(start.Add(w.length())) {
				return true
			}
		}
	}
	return false
}

// NextOpening returns the next moment the restaurant opens after `at` (within a week), if it ever does.
func NextOpening(windows []OpeningWindow, closures []string, at time.Time, loc *time.Location) (time.Time, bool) {
	at = at.In(loc)
	var best time.Time
	found := false
	for dayOffset := 0; dayOffset <= 7; dayOffset++ {
		midnight := localMidnight(at, dayOffset, loc)
		if containsDate(closures, midnight.Format("2006-01-02")) {
			continue
		}
		for _, w := range windows {
			if w.Weekday != midnight.Weekday() {
				continue
			}
			if start := w.startOn(midnight); start.After(at) && (!found || start.Before(best)) {
				best, found = start, true
			}
		}
	}
	return best, found
}

func localMidnight(t time.Time, dayOffset int, loc *time.Location) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d+dayOffset, 0, 0, 0, 0, loc)
}

func containsDate(dates []string, d string) bool {
	for _, x := range dates {
		if x == d {
			return true
		}
	}
	return false
}

// RestaurantStatus is the administrator's decision on a restaurant.
type RestaurantStatus string

const (
	RestaurantDraft         RestaurantStatus = "draft"
	RestaurantPendingReview RestaurantStatus = "pending_review"
	RestaurantApproved      RestaurantStatus = "approved"
	RestaurantSuspended     RestaurantStatus = "suspended"
)

// RestaurantState is what decides whether orders can be taken right now.
type RestaurantState struct {
	Status    RestaurantStatus
	Accepting bool // the restaurant's own "busy" switch
	Windows   []OpeningWindow
	Closures  []string
}

// Reason an order cannot be placed now; empty when it can.
type NotOrderable string

const (
	OrderableNow       NotOrderable = ""
	NotApproved        NotOrderable = "not_approved"
	PausedByRestaurant NotOrderable = "paused"
	ClosedNow          NotOrderable = "closed"
)

// CanTakeOrders applies, in order: approval, the restaurant's pause switch, the opening hours.
func (r RestaurantState) CanTakeOrders(at time.Time, loc *time.Location) NotOrderable {
	switch {
	case r.Status != RestaurantApproved:
		return NotApproved
	case !r.Accepting:
		return PausedByRestaurant
	case !OpenAt(r.Windows, r.Closures, at, loc):
		return ClosedNow
	}
	return OrderableNow
}

// OptionGroup is a choice a dish asks for ("Size", "Extras"): between Min and Max options of its list.
type OptionGroup struct {
	ID      string
	Name    string
	Min     int
	Max     int
	Options []Option
}

// Option is one answer, possibly with a surcharge. A price can only add: nothing makes a dish cheaper than its price.
type Option struct {
	ID              string
	Name            string
	PriceDeltaMinor int64
	Available       bool
}

// Validate checks a group as the restaurant defines it.
func (g OptionGroup) Validate() error {
	if g.Name == "" || g.Max < 1 || g.Min < 0 || g.Min > g.Max || len(g.Options) == 0 || g.Max > len(g.Options) {
		return fmt.Errorf("%w: group %q", ErrInvalidOptions, g.Name)
	}
	seen := map[string]bool{}
	for _, o := range g.Options {
		if o.ID == "" || o.Name == "" || o.PriceDeltaMinor < 0 || seen[o.ID] {
			return fmt.Errorf("%w: option %q of group %q", ErrInvalidOptions, o.Name, g.Name)
		}
		seen[o.ID] = true
	}
	return nil
}

// OptionChoice is what the customer picked in one group (ids only: names and prices never come from the client).
type OptionChoice struct {
	GroupID   string   `json:"group_id"`
	OptionIDs []string `json:"option_ids"`
}

// ChosenOption is a choice frozen with its name and price, to be kept on the order line.
type ChosenOption struct {
	GroupID         string
	GroupName       string
	OptionID        string
	Name            string
	PriceDeltaMinor int64
}

// MaxUnitPriceMinor bounds a priced dish so that quantity * price cannot overflow.
const MaxUnitPriceMinor = int64(1) << 40

// PriceDish returns the unit price of a dish with the chosen options and the options to freeze on the order line.
// It refuses a group the dish does not have, a group chosen twice, an unknown or unavailable or repeated option, and a
// number of options outside the group's min and max (a required group left out counts as zero chosen).
func PriceDish(baseMinor int64, groups []OptionGroup, choices []OptionChoice) (int64, []ChosenOption, error) {
	if baseMinor < 0 || baseMinor > MaxUnitPriceMinor {
		return 0, nil, fmt.Errorf("%w: base price", ErrInvalidOptions)
	}
	byID := make(map[string]OptionGroup, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	picked := map[string][]string{}
	for _, c := range choices {
		if _, ok := byID[c.GroupID]; !ok {
			return 0, nil, fmt.Errorf("%w: unknown group", ErrInvalidOptions)
		}
		if _, dup := picked[c.GroupID]; dup {
			return 0, nil, fmt.Errorf("%w: group chosen twice", ErrInvalidOptions)
		}
		picked[c.GroupID] = c.OptionIDs
	}
	total := baseMinor
	var chosen []ChosenOption
	for _, g := range groups { // the dish's own order, so the frozen list is stable
		ids := picked[g.ID]
		if len(ids) < g.Min || len(ids) > g.Max {
			return 0, nil, fmt.Errorf("%w: %q needs between %d and %d choices", ErrInvalidOptions, g.Name, g.Min, g.Max)
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				return 0, nil, fmt.Errorf("%w: option chosen twice", ErrInvalidOptions)
			}
			seen[id] = true
			var found *Option
			for i := range g.Options {
				if g.Options[i].ID == id {
					found = &g.Options[i]
				}
			}
			if found == nil || !found.Available {
				return 0, nil, fmt.Errorf("%w: %q is not available", ErrInvalidOptions, id)
			}
			total += found.PriceDeltaMinor
			if total > MaxUnitPriceMinor {
				return 0, nil, fmt.Errorf("%w: price too high", ErrInvalidOptions)
			}
			chosen = append(chosen, ChosenOption{GroupID: g.ID, GroupName: g.Name, OptionID: found.ID, Name: found.Name, PriceDeltaMinor: found.PriceDeltaMinor})
		}
	}
	return total, chosen, nil
}

// FoodStatus is where a food order stands with the restaurant. The payment and the delivery have their own states.
type FoodStatus string

const (
	FoodAwaitingPayment    FoodStatus = "awaiting_payment"
	FoodAwaitingAcceptance FoodStatus = "awaiting_acceptance"
	FoodAccepted           FoodStatus = "accepted"
	FoodPreparing          FoodStatus = "preparing"
	FoodReady              FoodStatus = "ready"
	FoodCompleted          FoodStatus = "completed"
	FoodRejected           FoodStatus = "rejected"  // the restaurant said no (refunded)
	FoodExpired            FoodStatus = "expired"   // nobody answered in time (refunded)
	FoodCancelled          FoodStatus = "cancelled" // the customer, before acceptance (refunded)
)

var foodTransitions = map[FoodStatus][]FoodStatus{
	FoodAwaitingPayment:    {FoodAwaitingAcceptance, FoodCancelled},
	FoodAwaitingAcceptance: {FoodAccepted, FoodRejected, FoodExpired, FoodCancelled},
	FoodAccepted:           {FoodPreparing, FoodCancelled},
	FoodPreparing:          {FoodReady},
	FoodReady:              {FoodCompleted},
}

// CanMoveTo reports whether the order may go from s to next.
func (s FoodStatus) CanMoveTo(next FoodStatus) bool {
	for _, n := range foodTransitions[s] {
		if n == next {
			return true
		}
	}
	return false
}

// Terminal states: nothing follows them.
func (s FoodStatus) Terminal() bool {
	return s == FoodCompleted || s == FoodRejected || s == FoodExpired || s == FoodCancelled
}

// RefundsThePayment is true for the endings that return the customer's money in full.
func (s FoodStatus) RefundsThePayment() bool {
	return s == FoodRejected || s == FoodExpired || s == FoodCancelled
}

// CheckFoodTransition returns ErrInvalidFoodStatus for a move the lifecycle does not allow.
func CheckFoodTransition(from, to FoodStatus) error {
	if !from.CanMoveTo(to) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidFoodStatus, from, to)
	}
	return nil
}

// AcceptDeadline is when an unanswered order expires: the payment time plus the acceptance window.
func AcceptDeadline(paidAt time.Time, window time.Duration) time.Time { return paidAt.Add(window) }

// SortWindows orders windows by weekday then opening time (a stable display order).
func SortWindows(w []OpeningWindow) {
	sort.SliceStable(w, func(i, j int) bool {
		if w[i].Weekday != w[j].Weekday {
			return w[i].Weekday < w[j].Weekday
		}
		return w[i].Open < w[j].Open
	})
}

// MinimumOrderMet reports whether the food subtotal (delivery fee excluded) reaches the restaurant's minimum.
func MinimumOrderMet(subtotalMinor, minimumMinor int64) bool { return subtotalMinor >= minimumMinor }
