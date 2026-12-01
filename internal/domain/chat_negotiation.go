package domain

import (
	"context"
	"time"
)

// ChatNegotiation is a negotiation being prepared or followed in a conversation: the questions asked before a request
// is sent, the confirmation waited for, or the offers last listed so that "accept 2" names one of them.
type ChatNegotiation struct {
	Step     string                   `json:"step"`
	Listings []ChatNegotiationListing `json:"listings,omitempty"`
	Quantity int                      `json:"quantity,omitempty"`
	// TargetMinor is the unit price wished for; MaxMinor the buyer's ceiling, never told to a supplier.
	TargetMinor int64 `json:"target_minor,omitempty"`
	MaxMinor    int64 `json:"max_minor,omitempty"`
	// Said is a price written with the request, before the offer was chosen.
	Said string `json:"said,omitempty"`
	// The offers and requests as numbered in the last list shown.
	Offers   []ChatNegotiationOffer `json:"offers,omitempty"`
	Requests []string               `json:"requests,omitempty"`
	// What the awaited confirmation is about.
	Chosen       *ChatNegotiationOffer `json:"chosen,omitempty"`
	CounterMinor int64                 `json:"counter_minor,omitempty"`
	// Token names the confirmation being waited for.
	Token     string `json:"token,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
}

// ChatNegotiationListing is an offer chosen to be negotiated.
type ChatNegotiationListing struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	UnitMinor int64  `json:"unit_minor"`
	Currency  string `json:"currency"`
}

// ChatNegotiationOffer names one supplier's offer (or, with only NegotiationID, a whole request).
type ChatNegotiationOffer struct {
	NegotiationID string `json:"negotiation_id"`
	ParticipantID string `json:"participant_id,omitempty"`
	OfferID       string `json:"offer_id,omitempty"`
}

// NegotiationNotice is a negotiation started from a chat, whose buyer is told there when suppliers answer.
type NegotiationNotice struct {
	NegotiationID string
	UserID        string
	Phone         string
	Language      string
	// Seen names what the buyer was already told.
	Seen []string
}

// NegotiationNoticeStore keeps the negotiations to report on, across restarts.
type NegotiationNoticeStore interface {
	// Save records a negotiation to follow; saving it again changes nothing.
	Save(ctx context.Context, notice NegotiationNotice) error
	// MarkSeen replaces what the buyer was told.
	MarkSeen(ctx context.Context, negotiationID string, seen []string) error
	// Delete stops following a negotiation.
	Delete(ctx context.Context, negotiationID string) error
	// DeleteForUser stops following every negotiation of a person.
	DeleteForUser(ctx context.Context, userID string) error
	// Pending returns the negotiations followed for less than maxAge and removes older ones.
	Pending(ctx context.Context, maxAge time.Duration) ([]NegotiationNotice, error)
}
