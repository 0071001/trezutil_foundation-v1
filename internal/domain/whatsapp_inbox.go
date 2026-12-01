package domain

import (
	"context"
	"time"
)

// InboundItem is one incoming message waiting in the durable inbox.
type InboundItem struct {
	ID                int64
	AccountExternalID string // the platform number it was sent to
	Sender            string
	ConversationRef   string
	Message           Message
	// Attempts counts the times it has been taken for processing, this one
	// included.
	Attempts int
}

// What became of the reply to a processed message.
const (
	ReplySent   = "sent"
	ReplyFailed = "failed"
	ReplyNone   = "none" // nothing to answer
)

// WhatsAppInbox keeps incoming messages until they are processed. Messages of
// one sender are claimed one at a time, in the order they arrived.
type WhatsAppInbox interface {
	// Enqueue stores messages; one already stored is left as it is. It returns
	// how many were new.
	Enqueue(ctx context.Context, items []InboundItem) (int, error)
	// Claim takes the next message due: pending, or left processing longer than
	// staleAfter by a process that stopped. ok is false when nothing is due.
	Claim(ctx context.Context, staleAfter time.Duration) (item InboundItem, ok bool, err error)
	// Complete finishes a message, with what became of its reply.
	Complete(ctx context.Context, id int64, replyStatus, note string) error
	// Retry gives a message back, to be taken again after a delay.
	Retry(ctx context.Context, id int64, reason string, after time.Duration) error
	// Bury sets a message aside for a person to look at.
	Bury(ctx context.Context, id int64, reason string) error
	// Cleanup removes processed messages older than keep.
	Cleanup(ctx context.Context, keep time.Duration) (int64, error)
}
