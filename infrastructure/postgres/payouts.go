package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/trezutil/trezutil/internal/domain"
)

// PayoutStore implements domain.PayoutRepository.
type PayoutStore struct{ db *sql.DB }

// NewPayoutStore creates a PayoutStore.
func NewPayoutStore(db *sql.DB) *PayoutStore { return &PayoutStore{db: db} }

// Earnings reads every order with money captured. An order's attempts are added up, so a failed attempt beside the
// successful one changes nothing.
func (s *PayoutStore) Earnings(ctx context.Context, organizationID, courierID string) ([]domain.EarningRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.organization_id, paid.currency, paid.net, paid.captured_at, o.status,
			COALESCE(d.carrier, ''), COALESCE(d.fee_minor, 0), COALESCE(d.status, ''), COALESCE(d.courier_id, ''), COALESCE(d.courier_payout, 0)
		FROM (
			SELECT order_id, currency, SUM(amount_minor - refunded_amount_minor) AS net, MIN(COALESCE(captured_at, created_at)) AS captured_at
			FROM payments WHERE status IN ('captured', 'partially_refunded', 'refunded')
			GROUP BY order_id, currency
		) paid
		JOIN orders o ON o.id = paid.order_id
		LEFT JOIN deliveries d ON d.order_id = o.id::text
		WHERE ($1 = '' OR o.organization_id::text = $1) AND ($2 = '' OR d.courier_id = $2)
		ORDER BY paid.captured_at`, organizationID, courierID)
	if err != nil {
		return nil, fmt.Errorf("failed to read earnings: %w", err)
	}
	defer rows.Close()
	var out []domain.EarningRow
	for rows.Next() {
		var r domain.EarningRow
		var status, carrier, delivery string
		if err := rows.Scan(&r.OrderID, &r.OrganizationID, &r.Currency, &r.NetMinor, &r.CapturedAt, &status, &carrier, &r.FeeMinor, &delivery, &r.CourierID, &r.CourierPayout); err != nil {
			return nil, err
		}
		r.OrderStatus, r.Carrier, r.DeliveryStatus = domain.OrderStatus(status), domain.Carrier(carrier), domain.DeliveryStatus(delivery)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PayoutStore) Payouts(ctx context.Context, payeeType, payeeID string) ([]domain.Payout, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, payee_type, payee_id, amount_minor, currency, method, reference, note, request_key, created_by, created_at
		FROM payouts WHERE ($1 = '' OR payee_type = $1) AND ($2 = '' OR payee_id = $2)
		ORDER BY created_at DESC, id LIMIT 5000`, payeeType, payeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payout
	for rows.Next() {
		var p domain.Payout
		if err := rows.Scan(&p.ID, &p.PayeeType, &p.PayeeID, &p.AmountMinor, &p.Currency, &p.Method, &p.Reference, &p.Note, &p.RequestKey, &p.CreatedBy, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PayoutStore) Record(ctx context.Context, p *domain.Payout) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO payouts (id, payee_type, payee_id, amount_minor, currency, method, reference, note, request_key, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) ON CONFLICT (request_key) DO NOTHING`,
		p.ID, p.PayeeType, p.PayeeID, p.AmountMinor, p.Currency, p.Method, p.Reference, p.Note, p.RequestKey, p.CreatedBy, p.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("failed to record payout: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *PayoutStore) Rates(ctx context.Context) ([]domain.CommissionRate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT bps, effective_from FROM commission_rates ORDER BY effective_from`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.CommissionRate
	for rows.Next() {
		var r domain.CommissionRate
		if err := rows.Scan(&r.BPS, &r.EffectiveFrom); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PayoutStore) AddRate(ctx context.Context, id string, bps int, from time.Time, by string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO commission_rates (id, bps, effective_from, created_by) VALUES ($1, $2, $3, $4)`, id, bps, from, by)
	return err
}

// Payees gives the name and number to pay: the business (its first shop's phone) or the courier.
func (s *PayoutStore) Payees(ctx context.Context, payeeType string, ids []string) (map[string]domain.Payee, error) {
	query := `SELECT o.id::text, o.display_name, COALESCE((SELECT st.phone FROM stores st WHERE st.organization_id = o.id ORDER BY st.created_at LIMIT 1), o.phone, '')
		FROM organizations o WHERE o.id::text = ANY ($1)`
	if payeeType == domain.PayeeCourier {
		query = `SELECT id, name, phone FROM couriers WHERE id = ANY ($1)`
	}
	rows, err := s.db.QueryContext(ctx, query, pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("failed to read payees: %w", err)
	}
	defer rows.Close()
	out := map[string]domain.Payee{}
	for rows.Next() {
		var id string
		var p domain.Payee
		if err := rows.Scan(&id, &p.Name, &p.Phone); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}
