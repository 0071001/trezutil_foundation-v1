package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/trezutil/trezutil/internal/domain"
)

// NegotiationNoticeStore is the PostgreSQL implementation of domain.NegotiationNoticeStore.
type NegotiationNoticeStore struct{ db *sql.DB }

// NewNegotiationNoticeStore creates a NegotiationNoticeStore.
func NewNegotiationNoticeStore(db *sql.DB) *NegotiationNoticeStore {
	return &NegotiationNoticeStore{db: db}
}

// Save records a negotiation to follow; saving it again changes nothing.
func (s *NegotiationNoticeStore) Save(ctx context.Context, n domain.NegotiationNotice) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO whatsapp_negotiation_notices (negotiation_id, user_id, phone, language, seen)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (negotiation_id) DO NOTHING`,
		n.NegotiationID, n.UserID, n.Phone, n.Language, pq.Array(append([]string{}, n.Seen...)))
	if err != nil {
		return fmt.Errorf("save negotiation notice: %w", err)
	}
	return nil
}

// MarkSeen replaces what the buyer was told.
func (s *NegotiationNoticeStore) MarkSeen(ctx context.Context, negotiationID string, seen []string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE whatsapp_negotiation_notices SET seen = $2 WHERE negotiation_id = $1`,
		negotiationID, pq.Array(append([]string{}, seen...))); err != nil {
		return fmt.Errorf("mark negotiation notice: %w", err)
	}
	return nil
}

// Delete stops following a negotiation.
func (s *NegotiationNoticeStore) Delete(ctx context.Context, negotiationID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_negotiation_notices WHERE negotiation_id = $1`, negotiationID); err != nil {
		return fmt.Errorf("delete negotiation notice: %w", err)
	}
	return nil
}

// DeleteForUser stops following every negotiation of a person.
func (s *NegotiationNoticeStore) DeleteForUser(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_negotiation_notices WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("stop negotiation notices: %w", err)
	}
	return nil
}

// Pending returns the negotiations followed for less than maxAge and removes older ones.
func (s *NegotiationNoticeStore) Pending(ctx context.Context, maxAge time.Duration) ([]domain.NegotiationNotice, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_negotiation_notices WHERE created_at < NOW() - make_interval(secs => $1)`, maxAge.Seconds()); err != nil {
		return nil, fmt.Errorf("prune negotiation notices: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT negotiation_id, user_id, phone, language, seen
		FROM whatsapp_negotiation_notices ORDER BY created_at, negotiation_id`)
	if err != nil {
		return nil, fmt.Errorf("list negotiation notices: %w", err)
	}
	defer rows.Close()
	var out []domain.NegotiationNotice
	for rows.Next() {
		var n domain.NegotiationNotice
		if err := rows.Scan(&n.NegotiationID, &n.UserID, &n.Phone, &n.Language, pq.Array(&n.Seen)); err != nil {
			return nil, fmt.Errorf("read negotiation notice: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
