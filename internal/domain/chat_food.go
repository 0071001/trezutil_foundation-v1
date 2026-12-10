package domain

// ChatFood is a meal being ordered in a conversation: where the person is, the restaurant, the cart, and the question
// the next message answers.
type ChatFood struct {
	Step      string         `json:"step"`
	Latitude  float64        `json:"latitude,omitempty"`
	Longitude float64        `json:"longitude,omitempty"`
	Stores    []string       `json:"stores,omitempty"` // restaurants offered, in the order shown
	StoreID   string         `json:"store_id,omitempty"`
	Name      string         `json:"name,omitempty"`
	Dishes    []string       `json:"dishes,omitempty"` // dishes shown, in the order shown
	Lines     []ChatFoodLine `json:"lines,omitempty"`
	Picking   *ChatFoodLine  `json:"picking,omitempty"` // the dish whose choices are being asked
	Group     int            `json:"group,omitempty"`   // which of its option groups
	Mode      string         `json:"mode,omitempty"`
	Zones     []string       `json:"zones,omitempty"`
	ZoneID    string         `json:"zone_id,omitempty"`
	Address   string         `json:"address,omitempty"`
	Key       string         `json:"key,omitempty"` // one order per confirmed cart
	UpdatedAt int64          `json:"updated_at"`
}

// ChatFoodLine is a dish of the cart.
type ChatFoodLine struct {
	ListingID string         `json:"listing_id"`
	Title     string         `json:"title"`
	Quantity  int            `json:"quantity"`
	Choices   []OptionChoice `json:"choices,omitempty"`
}
