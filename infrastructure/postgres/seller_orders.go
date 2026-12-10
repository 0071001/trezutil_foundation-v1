package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// SellerOrderStore implements domain.SellerOrderRepository and the refund queue of refused orders.
type SellerOrderStore struct{ db *sql.DB }

// NewSellerOrderStore creates a SellerOrderStore.
func NewSellerOrderStore(db *sql.DB) *SellerOrderStore { return &SellerOrderStore{db: db} }

const sellerOrderColumns = `order_id, organization_id, store_id, buyer_id, status, ready_when, reason, summary, goods_minor, currency, has_delivery, refund_state, created_at`

func (s *SellerOrderStore) query(ctx context.Context, tail string, args ...interface{}) ([]domain.SellerOrder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sellerOrderColumns+` FROM seller_orders `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to read seller orders: %w", err)
	}
	defer rows.Close()
	var out []domain.SellerOrder
	for rows.Next() {
		var o domain.SellerOrder
		var status string
		if err := rows.Scan(&o.OrderID, &o.OrganizationID, &o.StoreID, &o.BuyerID, &status, &o.ReadyWhen, &o.Reason, &o.Summary,
			&o.GoodsMinor, &o.Currency, &o.HasDelivery, &o.RefundState, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.Status = domain.SellerOrderStatus(status)
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *SellerOrderStore) NewlyPaid(ctx context.Context, since time.Time, limit int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id::text FROM orders o
		WHERE o.status = 'paid' AND o.updated_at >= $1
		  AND NOT EXISTS (SELECT 1 FROM seller_orders so WHERE so.order_id = o.id::text)
		  AND NOT EXISTS (SELECT 1 FROM food_orders f WHERE f.order_id = o.id::text)
		ORDER BY o.updated_at LIMIT $2`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to read newly paid orders: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *SellerOrderStore) Create(ctx context.Context, o *domain.SellerOrder) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO seller_orders (order_id, organization_id, store_id, buyer_id, status, summary, goods_minor, currency, has_delivery, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (order_id) DO NOTHING`,
		o.OrderID, o.OrganizationID, o.StoreID, o.BuyerID, string(o.Status), o.Summary, o.GoodsMinor, o.Currency, o.HasDelivery, o.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to follow a paid order: %w", err)
	}
	return nil
}

// Reconcile never goes back: an order only moves forward here, whatever the order table says.
func (s *SellerOrderStore) Reconcile(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE seller_orders so SET status = n.status, updated_at = NOW()
		FROM (
			SELECT so2.order_id, CASE
				WHEN o.status IN ('fulfilled', 'completed') THEN 'done'
				WHEN o.status IN ('cancelled', 'refunded', 'expired') THEN 'cancelled'
				WHEN o.status = 'ready_for_fulfillment' AND so2.status IN ('new', 'accepted') THEN 'ready'
				WHEN o.status IN ('confirmed', 'processing') AND so2.status = 'new' THEN 'accepted'
				END AS status
			FROM seller_orders so2 JOIN orders o ON o.id::text = so2.order_id
			WHERE so2.status IN ('new', 'accepted', 'ready')
		) n
		WHERE so.order_id = n.order_id AND n.status IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("failed to reconcile seller orders: %w", err)
	}
	return nil
}

// Move also clears the announced mark when the readiness is first told, so the buyer hears it.
func (s *SellerOrderStore) Move(ctx context.Context, o *domain.SellerOrder, from domain.SellerOrderStatus) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE seller_orders
		SET status = $3, reason = $4, refund_state = $5,
		    notified = CASE WHEN ready_when <> $6 THEN '' ELSE notified END, ready_when = $6, updated_at = NOW()
		WHERE order_id = $1 AND status IN ($2, $3)`,
		o.OrderID, string(from), string(o.Status), o.Reason, o.RefundState, o.ReadyWhen)
	if err != nil {
		return fmt.Errorf("failed to move a seller order: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return domain.ErrSellerOrderState
	}
	return nil
}

func (s *SellerOrderStore) Open(ctx context.Context, limit int) ([]domain.SellerOrder, error) {
	return s.query(ctx, `WHERE status IN ('new', 'accepted', 'ready') ORDER BY created_at LIMIT $1`, limit)
}

func (s *SellerOrderStore) ToNotify(ctx context.Context, limit int) ([]domain.SellerOrder, error) {
	return s.query(ctx, `WHERE notified <> status ORDER BY created_at LIMIT $1`, limit)
}

func (s *SellerOrderStore) Notified(ctx context.Context, orderID string, status domain.SellerOrderStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE seller_orders SET notified = $2 WHERE order_id = $1 AND status = $2`, orderID, string(status))
	return err
}

func (s *SellerOrderStore) Unanswered(ctx context.Context, before time.Time, limit int) ([]domain.SellerOrder, error) {
	return s.query(ctx, `WHERE status = 'new' AND notified = 'new' AND reminded_at IS NULL AND created_at < $1 ORDER BY created_at LIMIT $2`, before, limit)
}

func (s *SellerOrderStore) Reminded(ctx context.Context, orderID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE seller_orders SET reminded_at = NOW() WHERE order_id = $1`, orderID)
	return err
}

func (s *SellerOrderStore) SellerPhones(ctx context.Context, storeID, organizationID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT phone FROM stores WHERE id = $1 AND organization_id = $2 AND COALESCE(phone, '') <> ''
		UNION ALL
		SELECT u.phone FROM organization_members m JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $2 AND m.membership_role = 'owner' AND m.status = 'active' AND COALESCE(u.phone, '') <> ''`, storeID, organizationID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the seller's numbers: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var phone string
		if err := rows.Scan(&phone); err != nil {
			return nil, err
		}
		out = append(out, phone)
	}
	return out, rows.Err()
}

func (s *SellerOrderStore) ShopKeeper(ctx context.Context, storeID, organizationID string) (string, string, error) {
	var phone, member string
	err := s.db.QueryRowContext(ctx, `
		SELECT st.phone, m.user_id::text
		FROM stores st
		JOIN organization_members m ON m.organization_id = st.organization_id AND m.status = 'active' AND m.membership_role IN ('owner', 'admin', 'manager')
		JOIN users u ON u.id = m.user_id AND u.status <> 'suspended'
		WHERE st.id = $1 AND st.organization_id = $2
		ORDER BY CASE m.membership_role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, m.created_at
		LIMIT 1`, storeID, organizationID).Scan(&phone, &member)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("failed to read the shop's number: %w", err)
	}
	return phone, member, nil
}

// RefundsDue and SettleRefund let the payment service refund refused orders (payment.FoodRefundQueue).
func (s *SellerOrderStore) RefundsDue(ctx context.Context, limit int) ([]domain.FoodOrder, error) {
	list, err := s.query(ctx, `WHERE refund_state = 'requested' ORDER BY updated_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]domain.FoodOrder, 0, len(list))
	for _, o := range list {
		out = append(out, domain.FoodOrder{OrderID: o.OrderID, OrganizationID: o.OrganizationID})
	}
	return out, nil
}

func (s *SellerOrderStore) SettleRefund(ctx context.Context, orderID, state string) (int, error) {
	var attempts int
	err := s.db.QueryRowContext(ctx, `
		UPDATE seller_orders SET refund_state = $2, refund_attempts = refund_attempts + 1, updated_at = NOW()
		WHERE order_id = $1 RETURNING refund_attempts`, orderID, state).Scan(&attempts)
	return attempts, err
}
