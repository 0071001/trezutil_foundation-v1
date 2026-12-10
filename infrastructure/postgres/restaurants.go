package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/lib/pq"
	"github.com/trezutil/trezutil/internal/domain"
)

// RestaurantStore implements domain.RestaurantRepository.
type RestaurantStore struct{ db *sql.DB }

// NewRestaurantStore creates a RestaurantStore.
func NewRestaurantStore(db *sql.DB) *RestaurantStore { return &RestaurantStore{db: db} }

const restaurantColumns = `r.store_id, r.organization_id, s.name, COALESCE(s.description, ''), COALESCE(s.address, ''),
	r.status, r.accepting, r.cuisines, r.prep_minutes, r.min_order_minor, r.currency, r.pickup_allowed,
	r.latitude, r.longitude, r.review_note, r.rating_sum, r.rating_count`


func scanRestaurant(row rowScanner, extra ...interface{}) (*domain.Restaurant, error) {
	var r domain.Restaurant
	var status string
	var lat, lng sql.NullFloat64
	dest := []interface{}{&r.StoreID, &r.OrganizationID, &r.Name, &r.Description, &r.Address, &status, &r.Accepting,
		pq.Array(&r.Cuisines), &r.PrepMinutes, &r.MinOrderMinor, &r.Currency, &r.PickupAllowed, &lat, &lng,
		&r.ReviewNote, &r.RatingSum, &r.RatingCount}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	r.Status = domain.RestaurantStatus(status)
	if lat.Valid && lng.Valid {
		r.Latitude, r.Longitude = &lat.Float64, &lng.Float64
	}
	return &r, nil
}

func (s *RestaurantStore) Get(ctx context.Context, storeID string) (*domain.Restaurant, error) {
	r, err := scanRestaurant(s.db.QueryRowContext(ctx,
		`SELECT `+restaurantColumns+` FROM restaurants r JOIN stores s ON s.id = r.store_id WHERE r.store_id = $1`, storeID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrRestaurantNotFound
	}
	return r, err
}

// Upsert writes what the restaurant sets. It never changes the administrator's status, the review note or the ratings,
// and it never moves a restaurant to another organization.
func (s *RestaurantStore) Upsert(ctx context.Context, r *domain.Restaurant) error {
	var lat, lng interface{}
	if r.Latitude != nil && r.Longitude != nil {
		lat, lng = *r.Latitude, *r.Longitude
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO restaurants (store_id, organization_id, status, accepting, cuisines, prep_minutes, min_order_minor, currency, pickup_allowed, latitude, longitude)
		SELECT $1, $2, 'draft', $3, $4, $5, $6, $7, $8, $9, $10
		FROM stores WHERE id = $1 AND organization_id = $2
		ON CONFLICT (store_id) DO UPDATE SET accepting = EXCLUDED.accepting, cuisines = EXCLUDED.cuisines,
			prep_minutes = EXCLUDED.prep_minutes, min_order_minor = EXCLUDED.min_order_minor, currency = EXCLUDED.currency,
			pickup_allowed = EXCLUDED.pickup_allowed, latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, updated_at = NOW()
		WHERE restaurants.organization_id = EXCLUDED.organization_id`,
		r.StoreID, r.OrganizationID, r.Accepting, textList(r.Cuisines), r.PrepMinutes, r.MinOrderMinor, r.Currency, r.PickupAllowed, lat, lng)
	if err != nil {
		return fmt.Errorf("failed to save restaurant: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrRestaurantNotFound // the store is not this organization's
	}
	return nil
}

func (s *RestaurantStore) SetStatus(ctx context.Context, storeID string, status domain.RestaurantStatus, note string) error {
	return s.one(ctx, `UPDATE restaurants SET status = $2, review_note = $3, updated_at = NOW() WHERE store_id = $1`, storeID, string(status), note)
}

func (s *RestaurantStore) SetAccepting(ctx context.Context, storeID string, accepting bool) error {
	return s.one(ctx, `UPDATE restaurants SET accepting = $2, updated_at = NOW() WHERE store_id = $1`, storeID, accepting)
}

func (s *RestaurantStore) one(ctx context.Context, q string, args ...interface{}) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrRestaurantNotFound
	}
	return nil
}

func (s *RestaurantStore) list(ctx context.Context, where string, args ...interface{}) ([]domain.Restaurant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+restaurantColumns+` FROM restaurants r JOIN stores s ON s.id = r.store_id `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Restaurant
	for rows.Next() {
		r, err := scanRestaurant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *RestaurantStore) ByOrganization(ctx context.Context, organizationID string) ([]domain.Restaurant, error) {
	return s.list(ctx, `WHERE r.organization_id = $1 ORDER BY s.name`, organizationID)
}

func (s *RestaurantStore) PendingReview(ctx context.Context) ([]domain.Restaurant, error) {
	return s.list(ctx, `WHERE r.status = 'pending_review' ORDER BY r.updated_at LIMIT 200`)
}

// Near uses a bounding box (so the index serves), then the exact great-circle distance.
func (s *RestaurantStore) Near(ctx context.Context, lat, lng, radiusKm float64, cuisine string, max int) ([]domain.RestaurantDistance, error) {
	dLat := radiusKm / 111.0
	dLng := radiusKm / (111.0 * math.Max(0.1, math.Cos(lat*math.Pi/180)))
	rows, err := s.db.QueryContext(ctx, `
		SELECT * FROM (
			SELECT `+restaurantColumns+`,
				2 * 6371.0088 * asin(LEAST(1, sqrt(
					power(sin(radians(r.latitude - $1) / 2), 2) +
					cos(radians($1)) * cos(radians(r.latitude)) * power(sin(radians(r.longitude - $2) / 2), 2)))) AS km
			FROM restaurants r JOIN stores s ON s.id = r.store_id
			WHERE r.status = 'approved' AND r.latitude IS NOT NULL
				AND r.latitude BETWEEN $3 AND $4 AND r.longitude BETWEEN $5 AND $6
				AND ($7 = '' OR $7 = ANY (r.cuisines))
		) near
		WHERE km <= $8 ORDER BY km, name LIMIT $9`,
		lat, lng, lat-dLat, lat+dLat, lng-dLng, lng+dLng, cuisine, radiusKm, max)
	if err != nil {
		return nil, fmt.Errorf("failed to search nearby restaurants: %w", err)
	}
	defer rows.Close()
	var out []domain.RestaurantDistance
	for rows.Next() {
		var km float64
		r, err := scanRestaurant(rows, &km)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.RestaurantDistance{Restaurant: *r, Km: km})
	}
	return out, rows.Err()
}

func (s *RestaurantStore) Hours(ctx context.Context, storeIDs []string) (map[string][]domain.OpeningWindow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT store_id, weekday, open_minute, close_minute FROM restaurant_hours
		WHERE store_id = ANY ($1::uuid[]) ORDER BY store_id, weekday, open_minute`, pq.Array(storeIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]domain.OpeningWindow{}
	for rows.Next() {
		var id string
		var day, open, close int
		if err := rows.Scan(&id, &day, &open, &close); err != nil {
			return nil, err
		}
		out[id] = append(out[id], domain.OpeningWindow{Weekday: time.Weekday(day), Open: open, Close: close})
	}
	return out, rows.Err()
}

func (s *RestaurantStore) Closures(ctx context.Context, storeIDs []string, fromDay string) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT store_id, to_char(day, 'YYYY-MM-DD') FROM restaurant_closures
		WHERE store_id = ANY ($1::uuid[]) AND day >= $2::date ORDER BY day`, pq.Array(storeIDs), fromDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var id, day string
		if err := rows.Scan(&id, &day); err != nil {
			return nil, err
		}
		out[id] = append(out[id], day)
	}
	return out, rows.Err()
}

func (s *RestaurantStore) replace(ctx context.Context, del, storeID string, insert func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, del, storeID); err != nil {
		return err
	}
	if err := insert(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *RestaurantStore) ReplaceHours(ctx context.Context, storeID string, windows []domain.OpeningWindow) error {
	return s.replace(ctx, `DELETE FROM restaurant_hours WHERE store_id = $1`, storeID, func(tx *sql.Tx) error {
		for _, w := range windows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO restaurant_hours (store_id, weekday, open_minute, close_minute) VALUES ($1, $2, $3, $4)`,
				storeID, int(w.Weekday), w.Open, w.Close); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RestaurantStore) ReplaceClosures(ctx context.Context, storeID string, days []string) error {
	return s.replace(ctx, `DELETE FROM restaurant_closures WHERE store_id = $1`, storeID, func(tx *sql.Tx) error {
		for _, d := range days {
			if _, err := tx.ExecContext(ctx, `INSERT INTO restaurant_closures (store_id, day) VALUES ($1, $2::date) ON CONFLICT DO NOTHING`, storeID, d); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RestaurantStore) Sections(ctx context.Context, storeID string) ([]domain.MenuSection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, store_id, name, sort FROM menu_sections WHERE store_id = $1 ORDER BY sort, name`, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MenuSection
	for rows.Next() {
		var m domain.MenuSection
		if err := rows.Scan(&m.ID, &m.StoreID, &m.Name, &m.Sort); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *RestaurantStore) SaveSection(ctx context.Context, m domain.MenuSection) error {
	return s.one(ctx, `INSERT INTO menu_sections (id, store_id, name, sort) VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, sort = EXCLUDED.sort WHERE menu_sections.store_id = EXCLUDED.store_id`,
		m.ID, m.StoreID, m.Name, m.Sort)
}

func (s *RestaurantStore) DeleteSection(ctx context.Context, storeID, id string) error {
	return s.one(ctx, `DELETE FROM menu_sections WHERE id = $2 AND store_id = $1`, storeID, id)
}

// Dishes returns the menu: listings of the store that have a menu entry, with their option groups.
func (s *RestaurantStore) Dishes(ctx context.Context, storeID string) ([]domain.Dish, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.listing_id, m.store_id, COALESCE(m.section_id, ''), l.title, COALESCE(l.description, ''),
			COALESCE((SELECT url FROM listing_media x WHERE x.listing_id = l.id AND x.type = 'image'
				ORDER BY x.is_primary DESC, x.sort_order LIMIT 1), ''),
			ROUND(l.price_amount * 100)::bigint, l.price_currency, l.status = 'published', m.available, m.allergens,
			COALESCE(m.prep_minutes, 0), m.sort
		FROM menu_items m JOIN listings l ON l.id = m.listing_id AND l.store_id = m.store_id
		WHERE m.store_id = $1 ORDER BY m.sort, l.title`, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Dish
	index := map[string]int{}
	for rows.Next() {
		var d domain.Dish
		if err := rows.Scan(&d.ListingID, &d.StoreID, &d.SectionID, &d.Title, &d.Description, &d.ImageURL, &d.PriceMinor,
			&d.Currency, &d.Published, &d.Available, pq.Array(&d.Allergens), &d.PrepMinutes, &d.Sort); err != nil {
			return nil, err
		}
		index[d.ListingID] = len(out)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	opts, err := s.db.QueryContext(ctx, `
		SELECT g.listing_id, g.id, g.name, g.min_select, g.max_select, o.id, o.name, o.price_delta_minor, o.available
		FROM menu_option_groups g JOIN menu_options o ON o.group_id = g.id
		JOIN menu_items m ON m.listing_id = g.listing_id
		WHERE m.store_id = $1 ORDER BY g.sort, g.id, o.sort, o.id`, storeID)
	if err != nil {
		return nil, err
	}
	defer opts.Close()
	for opts.Next() {
		var listing string
		var g domain.OptionGroup
		var o domain.Option
		if err := opts.Scan(&listing, &g.ID, &g.Name, &g.Min, &g.Max, &o.ID, &o.Name, &o.PriceDeltaMinor, &o.Available); err != nil {
			return nil, err
		}
		i, ok := index[listing]
		if !ok {
			continue
		}
		groups := out[i].Groups
		if n := len(groups); n == 0 || groups[n-1].ID != g.ID {
			groups = append(groups, g)
		}
		groups[len(groups)-1].Options = append(groups[len(groups)-1].Options, o)
		out[i].Groups = groups
	}
	return out, opts.Err()
}

// SaveDish writes the menu entry and replaces the option groups in one transaction.
func (s *RestaurantStore) SaveDish(ctx context.Context, d domain.Dish) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var section interface{}
	if d.SectionID != "" {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM menu_sections WHERE id = $1 AND store_id = $2)`, d.SectionID, d.StoreID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: unknown menu section", domain.ErrInvalidRestaurant)
		}
		section = d.SectionID
	}
	var prep interface{}
	if d.PrepMinutes > 0 {
		prep = d.PrepMinutes
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO menu_items (listing_id, store_id, section_id, available, allergens, prep_minutes, sort)
		SELECT l.id, l.store_id, $3, $4, $5, $6, $7 FROM listings l
		WHERE l.id = $1 AND l.store_id = $2 AND l.listing_type = 'food'
		ON CONFLICT (listing_id) DO UPDATE SET section_id = EXCLUDED.section_id, available = EXCLUDED.available,
			allergens = EXCLUDED.allergens, prep_minutes = EXCLUDED.prep_minutes, sort = EXCLUDED.sort`,
		d.ListingID, d.StoreID, section, d.Available, textList(d.Allergens), prep, d.Sort)
	if err != nil {
		return fmt.Errorf("failed to save dish: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrDishNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM menu_option_groups WHERE listing_id = $1`, d.ListingID); err != nil {
		return err
	}
	for gi, g := range d.Groups {
		if _, err := tx.ExecContext(ctx, `INSERT INTO menu_option_groups (id, listing_id, name, min_select, max_select, sort) VALUES ($1, $2, $3, $4, $5, $6)`,
			g.ID, d.ListingID, g.Name, g.Min, g.Max, gi); err != nil {
			return fmt.Errorf("failed to save option group: %w", err)
		}
		for oi, o := range g.Options {
			if _, err := tx.ExecContext(ctx, `INSERT INTO menu_options (id, group_id, name, price_delta_minor, available, sort) VALUES ($1, $2, $3, $4, $5, $6)`,
				o.ID, g.ID, o.Name, o.PriceDeltaMinor, o.Available, oi); err != nil {
				return fmt.Errorf("failed to save option: %w", err)
			}
		}
	}
	return tx.Commit()
}

func (s *RestaurantStore) SetDishAvailable(ctx context.Context, storeID, listingID string, available bool) error {
	err := s.one(ctx, `UPDATE menu_items SET available = $3 WHERE store_id = $1 AND listing_id = $2`, storeID, listingID, available)
	if errors.Is(err, domain.ErrRestaurantNotFound) {
		return domain.ErrDishNotFound
	}
	return err
}

// textList writes a list column: an empty list, never NULL (the columns are NOT NULL).
func textList(v []string) interface{} {
	if v == nil {
		v = []string{}
	}
	return pq.Array(v)
}
