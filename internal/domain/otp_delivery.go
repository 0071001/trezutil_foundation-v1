package domain

import "context"

// What is known of a one-time code message. A provider accepting a message ("accepted") is not the message arriving:
// "sent", "delivered", "read" and "failed" only come from the provider's status webhooks.
const (
	DeliveryUnknown   = "unknown"
	DeliveryAccepted  = "accepted"
	DeliverySent      = "sent"
	DeliveryDelivered = "delivered"
	DeliveryRead      = "read"
	DeliveryFailed    = "failed"
)

// OTPReceiptProvider is an OTPProvider that says which message it sent, so its delivery can be followed.
type OTPReceiptProvider interface {
	OTPProvider
	// SendWithReceipt sends the code and returns the provider's message id ("" when it has none).
	SendWithReceipt(ctx context.Context, destination, code string) (messageID string, err error)
}

// OTPDelivery is what is known of the message carrying one challenge's code.
type OTPDelivery struct {
	Status    string
	ErrorCode string
}

// OTPDeliveryStore follows the delivery of sign-in codes.
type OTPDeliveryStore interface {
	// RecordSend notes the outcome of handing the message to the provider: DeliveryAccepted or DeliveryFailed.
	RecordSend(ctx context.Context, challengeID, messageID, status, errorCode string, now int64) error
	// RecordStatus applies a provider status to the challenge that sent messageID. It never goes back (a late "sent"
	// does not undo "delivered"). It reports false when no code was sent as that message.
	RecordStatus(ctx context.Context, messageID, status, errorCode string, now int64) (bool, error)
	// Delivery returns what is known for a challenge (DeliveryUnknown for an unknown id).
	Delivery(ctx context.Context, challengeID string) (OTPDelivery, error)
}

// NonceStore makes a sign-in nonce usable once.
type NonceStore interface {
	// ConsumeNonce records the nonce (by its hash) until expiresAt; false when it was already used.
	ConsumeNonce(ctx context.Context, hash string, expiresAt, now int64) (bool, error)
}
