package domain

// ChatPublishing is an offer being prepared in a conversation: what the seller sent so far (photos, a few lines), read
// into fields, until it is complete and the seller says yes.
type ChatPublishing struct {
	Step         string   `json:"step"`
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Price        float64  `json:"price,omitempty"`
	Currency     string   `json:"currency,omitempty"`
	Service      bool     `json:"service,omitempty"`
	Negotiable   bool     `json:"negotiable,omitempty"`
	Quantity     int      `json:"quantity,omitempty"`
	Photos       []string `json:"photos,omitempty"` // addresses of the photos, in the order sent
	CategoryID   string   `json:"category_id,omitempty"`
	CategoryName string   `json:"category_name,omitempty"`
	// Choices are the category ids offered when none fitted, in the order shown.
	Choices   []string `json:"choices,omitempty"`
	UpdatedAt int64    `json:"updated_at"`
}
