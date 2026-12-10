package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/trezutil/trezutil/internal/domain"
)

// FoodOrderStore implements domain.FoodOrderRepository.
type FoodOrderStore struct{ db *sql.DB }

// NewFoodOrderStore creates a FoodOrderStore.
func NewFoodOrderStore(db *sql.DB) *FoodOrderStore { return &FoodOrderStore{db: db} }

const foodOrderColumns = `order_id, store_id, organization_id, customer_id, restaurant_name, mode, status, prep_minutes,
	accept_deadline, paid_at, accepted_at, ready_at, reason, note, summary, total_minor, currency, refund_state, created_at`

func scanFoodOrder(row rowScanner) (*domain.FoodOrder, error) {
	var o domain.FoodOrder
	var status string
	var deadline, paid, accepted, ready sql.NullTime
	if err := row.Scan(&o.OrderID, &o.StoreID, &o.OrganizationID, &o.CustomerID, &o.RestaurantName, &o.Mode, &status, &o.PrepMinutes,
		&deadline, &paid, &accepted, &ready, &o.Reason, &o.Note, &o.Summary, &o.TotalMinor, &o.Currency, &o.RefundState, &o.CreatedAt); err != nil {
		return nil, err
	}
	o.Status = domain.FoodStatus(status)
	opt := func(t sql.NullTime) *time.Time {
		if !t.Valid {
			return nil
		}
		v := t.Time
		return &v
	}
	o.AcceptDeadline, o.PaidAt, o.AcceptedAt, o.ReadyAt = opt(deadline), opt(paid), opt(accepted), opt(ready)
	return &o, nil
}

func (s *FoodOrderStore) Create(ctx context.Context, o *domain.FoodOrder) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO food_orders (order_id, store_id, organization_id, customer_id, restaurant_name, mode, status, note, summary, total_minor, currency, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) ON CONFLICT (order_id) DO NOTHING`,
		o.OrderID, o.StoreID, o.OrganizationID, o.CustomerID, o.RestaurantName, o.Mode, string(o.Status), o.Note, o.Summary, o.TotalMinor, o.Currency, o.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to create food order: %w", err)
	}
	return nil
}

func (s *FoodOrderStore) Get(ctx context.Context, orderID string) (*domain.FoodOrder, error) {
	o, err := scanFoodOrder(s.db.QueryRowContext(ctx, `SELECT `+foodOrderColumns+` FROM food_orders WHERE order_id = $1`, orderID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrFoodOrderNotFound
	}
	return o, err
}

func (s *FoodOrderStore) query(ctx context.Context, tail string, args ...interface{}) ([]domain.FoodOrder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+foodOrderColumns+` FROM food_orders `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.FoodOrder
	for rows.Next() {
		o, err := scanFoodOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

func statusNames(list []domain.FoodStatus) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = string(s)
	}
	return out
}

func (s *FoodOrderStore) ForCustomer(ctx context.Context, customerID string, limit int) ([]domain.FoodOrder, error) {
	return s.query(ctx, `WHERE customer_id = $1 ORDER BY created_at DESC LIMIT $2`, customerID, limit)
}

func (s *FoodOrderStore) ForStore(ctx context.Context, storeID string, statuses []domain.FoodStatus, limit int) ([]domain.FoodOrder, error) {
	return s.query(ctx, `WHERE store_id = $1 AND status = ANY ($2) ORDER BY created_at DESC LIMIT $3`, storeID, pq.Array(statusNames(statuses)), limit)
}

func (s *FoodOrderStore) InStatus(ctx context.Context, statuses []domain.FoodStatus, limit int) ([]domain.FoodOrder, error) {
	return s.query(ctx, `WHERE status = ANY ($1) ORDER BY created_at LIMIT $2`, pq.Array(statusNames(statuses)), limit)
}

func (s *FoodOrderStore) Move(ctx context.Context, o *domain.FoodOrder, from domain.FoodStatus) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE food_orders SET status = $3, prep_minutes = $4, accept_deadline = $5, paid_at = $6, accepted_at = $7, ready_at = $8,
			reason = $9, refund_state = $10, updated_at = NOW()
		WHERE order_id = $1 AND status = $2`,
		o.OrderID, string(from), string(o.Status), o.PrepMinutes, o.AcceptDeadline, o.PaidAt, o.AcceptedAt, o.ReadyAt, o.Reason, o.RefundState)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrFoodWrongState
	}
	return nil
}

func (s *FoodOrderStore) RefundsDue(ctx context.Context, limit int) ([]domain.FoodOrder, error) {
	return s.query(ctx, `WHERE refund_state = 'requested' ORDER BY updated_at LIMIT $1`, limit)
}

func (s *FoodOrderStore) SettleRefund(ctx context.Context, orderID, state string) (int, error) {
	var attempts int
	err := s.db.QueryRowContext(ctx, `
		UPDATE food_orders SET refund_state = $2, refund_attempts = refund_attempts + 1, updated_at = NOW()
		WHERE order_id = $1 AND refund_state = 'requested' RETURNING refund_attempts`, orderID, state).Scan(&attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrFoodWrongState
	}
	return attempts, err
}

func (s *FoodOrderStore) ToNotify(ctx context.Context, limit int) ([]domain.FoodOrder, error) {
	return s.query(ctx, `WHERE notified <> status AND status <> 'awaiting_payment' AND updated_at > NOW() - INTERVAL '1 day' ORDER BY updated_at LIMIT $1`, limit)
}

func (s *FoodOrderStore) Notified(ctx context.Context, orderID string, status domain.FoodStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE food_orders SET notified = $2 WHERE order_id = $1`, orderID, string(status))
	return err
}
