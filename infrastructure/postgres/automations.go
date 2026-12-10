package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// AutomationStore implements domain.AutomationRepository.
type AutomationStore struct{ db *sql.DB }

// NewAutomationStore creates an AutomationStore.
func NewAutomationStore(db *sql.DB) *AutomationStore { return &AutomationStore{db: db} }

const automationColumns = `id, user_id, COALESCE(organization_id::text, ''), kind, params, state, active, last_fired_at, created_at`

func scanAutomation(row rowScanner) (*domain.Automation, error) {
	var a domain.Automation
	var params, state []byte
	var fired sql.NullTime
	if err := row.Scan(&a.ID, &a.UserID, &a.OrganizationID, &a.Kind, &params, &state, &a.Active, &fired, &a.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params, &a.Params); err != nil {
		return nil, fmt.Errorf("automation %s: %w", a.ID, err)
	}
	if err := json.Unmarshal(state, &a.State); err != nil {
		return nil, fmt.Errorf("automation %s: %w", a.ID, err)
	}
	if fired.Valid {
		a.LastFiredAt = &fired.Time
	}
	return &a, nil
}

func (s *AutomationStore) Create(ctx context.Context, a *domain.Automation) error {
	params, _ := json.Marshal(a.Params)
	state, _ := json.Marshal(a.State)
	var org interface{}
	if a.OrganizationID != "" {
		org = a.OrganizationID
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO automations (id, user_id, organization_id, kind, params, state, active, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, a.ID, a.UserID, org, a.Kind, string(params), string(state), a.Active, a.CreatedAt)
	return err
}

func (s *AutomationStore) Get(ctx context.Context, id string) (*domain.Automation, error) {
	a, err := scanAutomation(s.db.QueryRowContext(ctx, `SELECT `+automationColumns+` FROM automations WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrAutomationNotFound
	}
	return a, err
}

func (s *AutomationStore) list(ctx context.Context, tail string, args ...interface{}) ([]domain.Automation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+automationColumns+` FROM automations `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (s *AutomationStore) ByUser(ctx context.Context, userID string) ([]domain.Automation, error) {
	return s.list(ctx, `WHERE user_id = $1 ORDER BY created_at`, userID)
}

func (s *AutomationStore) Due(ctx context.Context, before time.Time, limit int) ([]domain.Automation, error) {
	return s.list(ctx, `WHERE active AND (last_run_at IS NULL OR last_run_at < $1) ORDER BY last_run_at NULLS FIRST LIMIT $2`, before, limit)
}

func (s *AutomationStore) exec(ctx context.Context, q string, args ...interface{}) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrAutomationNotFound
	}
	return nil
}

func (s *AutomationStore) SetActive(ctx context.Context, id string, active bool) error {
	return s.exec(ctx, `UPDATE automations SET active = $2 WHERE id = $1`, id, active)
}

func (s *AutomationStore) Delete(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM automations WHERE id = $1`, id)
}

func (s *AutomationStore) Ran(ctx context.Context, id string, state domain.AutomationState, at time.Time, fired bool) error {
	raw, _ := json.Marshal(state)
	return s.exec(ctx, `UPDATE automations SET state = $2, last_run_at = $3, last_fired_at = CASE WHEN $4 THEN $3 ELSE last_fired_at END WHERE id = $1`,
		id, string(raw), at, fired)
}

// likeEscape keeps a typed % or _ from being a wildcard.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// accents are folded on both sides so "beton" finds "béton".
const foldSQL = `translate(lower(%s), 'àâäéèêëîïôöùûüç', 'aaaeeeeiioouuuc')`

var foldText = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c")

func (s *AutomationStore) OffersUnder(ctx context.Context, words []string, currency string, maxMinor int64, excludeUser string, limit int) ([]domain.OfferMatch, error) {
	if len(words) == 0 {
		return nil, nil
	}
	args := []interface{}{currency, maxMinor, excludeUser, limit}
	where := ""
	text := fmt.Sprintf(foldSQL, `l.title || ' ' || COALESCE(l.description, '')`)
	for _, w := range words {
		args = append(args, "%"+likeEscape.Replace(foldText.Replace(strings.ToLower(w)))+"%")
		where += fmt.Sprintf(" AND %s LIKE $%d", text, len(args))
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.title, ROUND(l.price_amount * 100)::bigint, l.price_currency FROM listings l
		WHERE l.status = 'published' AND l.price_currency = $1 AND ROUND(l.price_amount * 100) <= $2 AND l.price_amount > 0
			AND NOT EXISTS (SELECT 1 FROM organization_members m WHERE m.organization_id = l.organization_id AND m.user_id::text = $3)`+where+`
		ORDER BY l.price_amount, l.created_at DESC LIMIT $4`, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to search offers: %w", err)
	}
	defer rows.Close()
	var out []domain.OfferMatch
	for rows.Next() {
		var o domain.OfferMatch
		if err := rows.Scan(&o.ListingID, &o.Title, &o.PriceMin, &o.Currency); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LowStock reads what sales consume (inventory) and falls back to the count written on the offer.
func (s *AutomationStore) LowStock(ctx context.Context, organizationID string, threshold int) ([]domain.StockLevel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, remaining FROM (
			SELECT l.id, l.title, COALESCE(
				(SELECT SUM(i.total - i.reserved - i.consumed) FROM inventory_resources i WHERE i.listing_id = l.id AND i.tenant_id = l.organization_id),
				(SELECT a.quantity - COALESCE(a.reserved_quantity, 0) FROM listing_availability a WHERE a.listing_id = l.id)) AS remaining
			FROM listings l WHERE l.organization_id = $1 AND l.status = 'published'
		) stock WHERE remaining IS NOT NULL AND remaining <= $2 ORDER BY remaining, title LIMIT 100`, organizationID, threshold)
	if err != nil {
		return nil, fmt.Errorf("failed to read stock: %w", err)
	}
	defer rows.Close()
	var out []domain.StockLevel
	for rows.Next() {
		var l domain.StockLevel
		if err := rows.Scan(&l.ListingID, &l.Title, &l.Remaining); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *AutomationStore) SoldOutDish(ctx context.Context, listingID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE menu_items SET available = FALSE WHERE listing_id = $1 AND available`, listingID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RestoreMenu leaves a dish whose counted stock is at zero as sold out.
func (s *AutomationStore) RestoreMenu(ctx context.Context, storeID string) (int, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE menu_items m SET available = TRUE WHERE m.store_id = $1 AND NOT m.available
			AND COALESCE((SELECT SUM(i.total - i.reserved - i.consumed) FROM inventory_resources i WHERE i.listing_id = m.listing_id), 1) > 0`, storeID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
