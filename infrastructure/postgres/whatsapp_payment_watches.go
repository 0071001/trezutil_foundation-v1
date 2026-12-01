package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// PaymentNoticeStore is the PostgreSQL implementation of domain.PaymentNoticeStore.
type PaymentNoticeStore struct{ db *sql.DB }

// NewPaymentNoticeStore creates a PaymentNoticeStore.
func NewPaymentNoticeStore(db *sql.DB) *PaymentNoticeStore { return &PaymentNoticeStore{db: db} }

// Save records a notice; saving the same payment again keeps one row.
func (s *PaymentNoticeStore) Save(ctx context.Context, n domain.PaymentNotice) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO whatsapp_payment_watches (payment_id, user_id, organization_id, order_id, phone, language)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (payment_id) DO NOTHING`,
		n.PaymentID, n.UserID, n.OrganizationID, n.OrderID, n.Phone, n.Language)
	if err != nil {
		return fmt.Errorf("save payment notice: %w", err)
	}
	return nil
}

// Delete forgets the notice of a payment.
func (s *PaymentNoticeStore) Delete(ctx context.Context, paymentID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_payment_watches WHERE payment_id = $1`, paymentID); err != nil {
		return fmt.Errorf("delete payment notice: %w", err)
	}
	return nil
}

// Pending returns the notices recorded within maxAge and removes older ones.
func (s *PaymentNoticeStore) Pending(ctx context.Context, maxAge time.Duration) ([]domain.PaymentNotice, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_payment_watches WHERE created_at < NOW() - make_interval(secs => $1)`, maxAge.Seconds()); err != nil {
		return nil, fmt.Errorf("prune payment notices: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT payment_id, user_id, organization_id, order_id, phone, language
		FROM whatsapp_payment_watches ORDER BY created_at, payment_id`)
	if err != nil {
		return nil, fmt.Errorf("list payment notices: %w", err)
	}
	defer rows.Close()
	var out []domain.PaymentNotice
	for rows.Next() {
		var n domain.PaymentNotice
		if err := rows.Scan(&n.PaymentID, &n.UserID, &n.OrganizationID, &n.OrderID, &n.Phone, &n.Language); err != nil {
			return nil, fmt.Errorf("read payment notice: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
