package domain

import (
	"context"
	"time"
)

// PaymentNotice is a payment asked for in a chat whose outcome the payer has not been told yet.
type PaymentNotice struct {
	PaymentID      string
	UserID         string
	OrganizationID string
	OrderID        string
	Phone          string
	Language       string
}

// PaymentNoticeStore keeps the notices still owed, across restarts.
type PaymentNoticeStore interface {
	// Save records a notice; saving the same payment again keeps one row.
	Save(ctx context.Context, notice PaymentNotice) error
	// Delete forgets the notice of a payment.
	Delete(ctx context.Context, paymentID string) error
	// Pending returns the notices recorded within maxAge and removes older ones.
	Pending(ctx context.Context, maxAge time.Duration) ([]PaymentNotice, error)
}
