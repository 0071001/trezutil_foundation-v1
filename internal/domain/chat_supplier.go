package domain

// ChatSupplierDesk is a supplier answering price requests in a conversation: the requests as numbered in the last list,
// the one being answered, and the offer being prepared.
type ChatSupplierDesk struct {
	Step string `json:"step"`
	// Requests are the participant ids as numbered in the last list shown.
	Requests []string `json:"requests,omitempty"`
	// Participant is the request being answered.
	Participant string `json:"participant,omitempty"`
	PriceMinor  int64  `json:"price_minor,omitempty"`
	Days        *int   `json:"days,omitempty"`
	// Token names the confirmation being waited for.
	Token     string `json:"token,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
}
