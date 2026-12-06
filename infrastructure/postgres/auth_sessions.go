package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// AuthSessionRepository implements domain.SessionStore.
type AuthSessionRepository struct {
	db        *sql.DB
	mu        sync.Mutex
	lastPurge time.Time
}

func NewAuthSessionRepository(db *sql.DB) *AuthSessionRepository { return &AuthSessionRepository{db: db} }

func (r *AuthSessionRepository) Register(ctx context.Context, s domain.RefreshSession, now int64) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO auth_sessions (id, family_id, user_id, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
		s.ID, s.FamilyID, s.UserID, toTime(now), toTime(s.ExpiresAt))
	if err != nil {
		return fmt.Errorf("failed to register session: %w", err)
	}
	r.purge(ctx, now)
	return nil
}

// purge forgets sessions that expired more than a day ago, at most once an hour per process.
func (r *AuthSessionRepository) purge(ctx context.Context, now int64) {
	r.mu.Lock()
	if time.Since(r.lastPurge) < time.Hour {
		r.mu.Unlock()
		return
	}
	r.lastPurge = time.Now()
	r.mu.Unlock()
	_, _ = r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE expires_at < $1`, toTime(now-86400))
}

func (r *AuthSessionRepository) Consume(ctx context.Context, id string, now, raceGrace int64) (domain.ConsumeResult, *domain.RefreshSession, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var s domain.RefreshSession
	var expires time.Time
	var used, revoked sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT family_id, user_id, expires_at, used_at, revoked_at FROM auth_sessions WHERE id = $1 FOR UPDATE`, id).
		Scan(&s.FamilyID, &s.UserID, &expires, &used, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ConsumeUnknown, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	s.ID, s.ExpiresAt = id, expires.Unix()
	switch {
	case revoked.Valid:
		return domain.ConsumeRevoked, nil, nil
	case used.Valid:
		if now-used.Time.Unix() <= raceGrace {
			return domain.ConsumeRaced, nil, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE auth_sessions SET revoked_at = $2 WHERE family_id = $1 AND revoked_at IS NULL`, s.FamilyID, toTime(now)); err != nil {
			return 0, nil, err
		}
		if err := tx.Commit(); err != nil {
			return 0, nil, err
		}
		return domain.ConsumeReused, &s, nil
	case s.ExpiresAt <= now:
		return domain.ConsumeExpired, nil, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_sessions SET used_at = $2 WHERE id = $1`, id, toTime(now)); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return domain.ConsumeOK, &s, nil
}

func (r *AuthSessionRepository) RevokeFamily(ctx context.Context, sessionID string, now int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE auth_sessions SET revoked_at = $2
		WHERE revoked_at IS NULL AND family_id = (SELECT family_id FROM auth_sessions WHERE id = $1)`, sessionID, toTime(now))
	return err
}

func (r *AuthSessionRepository) RevokeUser(ctx context.Context, userID string, now int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE auth_sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, toTime(now))
	return err
}
