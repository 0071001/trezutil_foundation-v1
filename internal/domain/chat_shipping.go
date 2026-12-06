package domain

// ChatShipping is the delivery of an order being chosen in a conversation, between the order being placed and its
// payment being offered: delivery or pick-up, the zone, the address with a landmark, one yes.
type ChatShipping struct {
	Step           string   `json:"step"`
	OrderID        string   `json:"order_id"`
	OrganizationID string   `json:"organization_id"`
	AmountMinor    int64    `json:"amount_minor"` // the order's total before any delivery fee
	Currency       string   `json:"currency"`
	Zones          []string `json:"zones,omitempty"` // zone ids, in the order shown
	ZoneID         string   `json:"zone_id,omitempty"`
	ZoneName       string   `json:"zone_name,omitempty"`
	FeeMinor       int64    `json:"fee_minor,omitempty"`
	Address        string   `json:"address,omitempty"`
	UpdatedAt      int64    `json:"updated_at"`
}
