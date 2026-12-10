package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAutomationNotFound = errors.New("automation not found")
	ErrInvalidAutomation  = errors.New("invalid automation")
)

// Kinds of automation. None moves money.
const (
	AutomationPriceAlert = "price_alert" // tell me when something is offered under a price
	AutomationStockAlert = "stock_alert" // tell my business when stock runs low; a dish at zero is marked sold out
	AutomationMenuReset  = "menu_reset"  // every morning, put the whole menu back on sale
)

// MaxAutomations is how many rules one person may have.
const MaxAutomations = 20

// AutomationParams are a rule's settings (only those of its kind are set).
type AutomationParams struct {
	Query     string `json:"query,omitempty"`
	MaxMinor  int64  `json:"max_minor,omitempty"`
	Currency  string `json:"currency,omitempty"`
	Threshold int    `json:"threshold,omitempty"`
	StoreID   string `json:"store_id,omitempty"`
	Hour      int    `json:"hour,omitempty"`
}

// AutomationState is what a rule has already said or done.
type AutomationState struct {
	Told    []string `json:"told,omitempty"`     // listing ids already announced
	LastDay string   `json:"last_day,omitempty"` // the day the daily action last ran
}

// Automation is one rule.
type Automation struct {
	ID             string
	UserID         string
	OrganizationID string
	Kind           string
	Params         AutomationParams
	State          AutomationState
	Active         bool
	LastFiredAt    *time.Time
	CreatedAt      time.Time
}

// OfferMatch is an offer a price alert found.
type OfferMatch struct {
	ListingID string
	Title     string
	PriceMin  int64
	Currency  string
}

// StockLevel is what is left of an offer.
type StockLevel struct {
	ListingID string
	Title     string
	Remaining int64
}

// AutomationRepository stores rules and answers the questions they ask.
type AutomationRepository interface {
	Create(ctx context.Context, a *Automation) error
	Get(ctx context.Context, id string) (*Automation, error)
	ByUser(ctx context.Context, userID string) ([]Automation, error)
	SetActive(ctx context.Context, id string, active bool) error
	Delete(ctx context.Context, id string) error
	// Due returns active rules not run since before, oldest first.
	Due(ctx context.Context, before time.Time, limit int) ([]Automation, error)
	// Ran records a run: the new state, and the time it told or did something (nil when it did nothing).
	Ran(ctx context.Context, id string, state AutomationState, at time.Time, fired bool) error
	// OffersUnder finds published offers containing every word, in that currency, at most that price, from another
	// organization than the person's own.
	OffersUnder(ctx context.Context, words []string, currency string, maxMinor int64, excludeUser string, limit int) ([]OfferMatch, error)
	// LowStock lists published offers of the organization with at most threshold left (offers without a stock count are
	// never listed).
	LowStock(ctx context.Context, organizationID string, threshold int) ([]StockLevel, error)
	// SoldOutDish marks a dish sold out; false when the listing is not on a menu or already was.
	SoldOutDish(ctx context.Context, listingID string) (bool, error)
	// RestoreMenu puts every dish of the store back on sale and returns how many changed.
	RestoreMenu(ctx context.Context, storeID string) (int, error)
}
