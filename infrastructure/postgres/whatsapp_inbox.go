package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// WhatsAppInbox implements domain.WhatsAppInbox on PostgreSQL.
type WhatsAppInbox struct {
	db *sql.DB
}

// NewWhatsAppInbox creates the inbox.
func NewWhatsAppInbox(db *sql.DB) *WhatsAppInbox {
	return &WhatsAppInbox{db: db}
}

// maxInboxError bounds the error text kept with a message.
const maxInboxError = 500

func clipReason(reason string) string {
	if r := []rune(reason); len(r) > maxInboxError {
		return string(r[:maxInboxError])
	}
	return reason
}

// Enqueue stores the messages of one webhook, all or none.
func (s *WhatsAppInbox) Enqueue(ctx context.Context, items []domain.InboundItem) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("enqueue: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	added := 0
	for _, item := range items {
		message, err := json.Marshal(item.Message)
		if err != nil {
			return 0, fmt.Errorf("enqueue: %w", err)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_inbox (account_external_id, sender, provider_message_id, conversation_ref, message)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (account_external_id, provider_message_id) DO NOTHING`,
			item.AccountExternalID, item.Sender, item.Message.IdempotencyKey, item.ConversationRef, string(message))
		if err != nil {
			return 0, fmt.Errorf("enqueue: %w", err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("enqueue: %w", err)
		}
		added += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("enqueue: %w", err)
	}
	return added, nil
}

// Claim takes the oldest message due whose sender has nothing earlier unfinished.
func (s *WhatsAppInbox) Claim(ctx context.Context, staleAfter time.Duration) (domain.InboundItem, bool, error) {
	var item domain.InboundItem
	var message []byte
	err := s.db.QueryRowContext(ctx, `
		WITH next AS (
			SELECT i.seq FROM whatsapp_inbox i
			WHERE ((i.status = 'pending' AND i.available_at <= NOW())
			    OR (i.status = 'processing' AND i.claimed_at < NOW() - make_interval(secs => $1)))
			  AND NOT EXISTS (SELECT 1 FROM whatsapp_inbox e
			        WHERE e.account_external_id = i.account_external_id AND e.sender = i.sender
			          AND e.status IN ('pending', 'processing') AND e.seq < i.seq)
			ORDER BY i.seq
			FOR UPDATE SKIP LOCKED
			LIMIT 1)
		UPDATE whatsapp_inbox w SET status = 'processing', claimed_at = NOW(), attempts = w.attempts + 1
		FROM next WHERE w.seq = next.seq
		RETURNING w.seq, w.account_external_id, w.sender, w.conversation_ref, w.message, w.attempts`,
		staleAfter.Seconds()).Scan(&item.ID, &item.AccountExternalID, &item.Sender, &item.ConversationRef, &message, &item.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.InboundItem{}, false, nil
	}
	if err != nil {
		return domain.InboundItem{}, false, fmt.Errorf("claim message: %w", err)
	}
	if err := json.Unmarshal(message, &item.Message); err != nil {
		// Unreadable: it would block this sender for ever.
		if berr := s.Bury(ctx, item.ID, "unreadable message: "+err.Error()); berr != nil {
			return domain.InboundItem{}, false, berr
		}
		return domain.InboundItem{}, false, nil
	}
	return item, true, nil
}

func (s *WhatsAppInbox) change(ctx context.Context, query string, args ...interface{}) error {
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update message: %w", err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("update message: not being processed")
	}
	return nil
}

// Complete finishes a claimed message.
func (s *WhatsAppInbox) Complete(ctx context.Context, id int64, replyStatus, note string) error {
	return s.change(ctx, `UPDATE whatsapp_inbox SET status = 'done', finished_at = NOW(), reply_status = $2, last_error = NULLIF($3, '')
		WHERE seq = $1 AND status = 'processing'`, id, replyStatus, clipReason(note))
}

// Retry gives a claimed message back.
func (s *WhatsAppInbox) Retry(ctx context.Context, id int64, reason string, after time.Duration) error {
	return s.change(ctx, `UPDATE whatsapp_inbox SET status = 'pending', claimed_at = NULL, last_error = $2,
		available_at = NOW() + make_interval(secs => $3) WHERE seq = $1 AND status = 'processing'`, id, clipReason(reason), after.Seconds())
}

// Bury sets a claimed message aside.
func (s *WhatsAppInbox) Bury(ctx context.Context, id int64, reason string) error {
	return s.change(ctx, `UPDATE whatsapp_inbox SET status = 'dead', finished_at = NOW(), last_error = $2
		WHERE seq = $1 AND status = 'processing'`, id, clipReason(reason))
}

// Cleanup removes processed messages older than keep; set-aside ones stay.
func (s *WhatsAppInbox) Cleanup(ctx context.Context, keep time.Duration) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM whatsapp_inbox WHERE status = 'done' AND finished_at < NOW() - make_interval(secs => $1)`, keep.Seconds())
	if err != nil {
		return 0, fmt.Errorf("clean inbox: %w", err)
	}
	return result.RowsAffected()
}

var _ domain.WhatsAppInbox = (*WhatsAppInbox)(nil)
