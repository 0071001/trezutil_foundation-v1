package domain

import "context"

// CheckoutState is the payment of one order carried on in a conversation.
type CheckoutState struct {
	Step           string `json:"step"`
	OrderID        string `json:"order_id"`
	OrganizationID string `json:"organization_id"`
	AmountMinor    int64  `json:"amount_minor"`
	Currency       string `json:"currency"`
	Network        string `json:"network,omitempty"`
	Phone          string `json:"phone,omitempty"`
	FirstName      string `json:"first_name,omitempty"`
	LastName       string `json:"last_name,omitempty"`
	Email          string `json:"email,omitempty"`
	PaymentID      string `json:"payment_id,omitempty"`
	// Attempt numbers the payments asked for; it only moves on after one has
	// definitely failed, so an unknown outcome can never be charged twice.
	Attempt int `json:"attempt"`
	// Token names the confirmation being waited for.
	Token     string `json:"token,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
}

// ChatPaymentOrder asks for an order to be paid by mobile money: the operator
// shows the payer a request, approved with their PIN on their own phone.
type ChatPaymentOrder struct {
	UserID, OrganizationID, OrderID string
	Amount                          Money
	Network                         string // vodacom_cd, airtel_cd or orange_cd
	Phone, FirstName, LastName      string
	Email, IdempotencyKey           string
}

// ChatPayment is where a payment stands.
type ChatPayment struct {
	ID     string
	Status PaymentStatus
	// Instructions is what the provider says the payer must do; Charged and Fee
	// are what is debited when the provider adds fees.
	Instructions, Charged, Fee string
}

// Paid reports that the money was taken.
func (p ChatPayment) Paid() bool {
	return p.Status == PaymentStatusCaptured || p.Status == PaymentStatusAuthorized
}

// Refused reports that this payment will never be taken.
func (p ChatPayment) Refused() bool {
	return p.Status == PaymentStatusFailed || p.Status == PaymentStatusCancelled || p.Status == PaymentStatusExpired
}

// ChatPaymentGateway starts and reads payments on behalf of the person in the
// conversation. Start returns ErrOrderNotPayable when the order is already paid
// or being paid, and ErrNoProvidersAvailable when it cannot be paid online.
type ChatPaymentGateway interface {
	Start(ctx context.Context, order ChatPaymentOrder) (ChatPayment, error)
	Status(ctx context.Context, userID, organizationID, paymentID string) (ChatPayment, error)
}
