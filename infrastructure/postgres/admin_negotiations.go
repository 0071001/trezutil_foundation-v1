package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

/* Read-only view of negotiations for the administration console. Nothing here writes. */

const adminNegotiationColumns = `
	n.id, n.title, n.status, n.currency, n.quantity, b.display_name,
	(SELECT count(*) FROM negotiation_participants p WHERE p.negotiation_id = n.id),
	(SELECT count(*) FROM negotiation_participants p WHERE p.negotiation_id = n.id
	   AND (p.status = 'declined' OR EXISTS (SELECT 1 FROM negotiation_offers o WHERE o.participant_id = p.id AND o.author = 'supplier'))),
	COALESCE((SELECT o.unit_minor FROM negotiation_offers o WHERE o.id = n.accepted_offer_id),
	         (SELECT min(o.unit_minor) FROM negotiation_offers o WHERE o.negotiation_id = n.id AND o.author = 'supplier' AND o.status = 'open'), 0),
	COALESCE(n.order_id::text, ''), n.deadline, n.created_at, n.updated_at`

func scanAdminNegotiation(row interface{ Scan(...any) error }) (domain.AdminNegotiation, error) {
	var n domain.AdminNegotiation
	var deadline, created, updated time.Time
	err := row.Scan(&n.ID, &n.Title, &n.Status, &n.Currency, &n.Quantity, &n.BuyerName, &n.Suppliers, &n.Answered, &n.BestUnitMinor,
		&n.OrderID, &deadline, &created, &updated)
	n.Deadline, n.CreatedAt, n.UpdatedAt = toUnix(deadline), toUnix(created), toUnix(updated)
	return n, err
}

// ListNegotiations returns one page, newest first, and the total that matches. The status is exact, or "open" or
// "unsuccessful" for the groups of statuses.
func (r *AdminRepository) ListNegotiations(ctx context.Context, f domain.AdminListFilter, limit, offset int) ([]domain.AdminNegotiation, int, error) {
	q := strings.TrimSpace(f.Query)
	pattern := likePattern(q)
	const from = `FROM negotiations n JOIN users b ON b.id = n.buyer_id`
	const where = `WHERE ($1 = '' OR n.id::text ILIKE $2 ESCAPE '\' OR n.title ILIKE $2 ESCAPE '\' OR b.display_name ILIKE $2 ESCAPE '\'
		   OR EXISTS (SELECT 1 FROM negotiation_participants p JOIN organizations org ON org.id = p.organization_id
		              WHERE p.negotiation_id = n.id AND org.display_name ILIKE $2 ESCAPE '\'))
		  AND ($3 = '' OR n.status = $3
		       OR ($3 = 'open' AND n.status IN ('soliciting', 'negotiating', 'awaiting_decision'))
		       OR ($3 = 'unsuccessful' AND n.status IN ('rejected', 'expired', 'cancelled')))`
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) `+from+` `+where, q, pattern, f.Status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count negotiations: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+adminNegotiationColumns+` `+from+` `+where+`
		ORDER BY n.created_at DESC, n.id LIMIT $4 OFFSET $5`, q, pattern, f.Status, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list negotiations: %w", err)
	}
	defer rows.Close()
	out := []domain.AdminNegotiation{}
	for rows.Next() {
		n, err := scanAdminNegotiation(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	return out, total, rows.Err()
}

// each runs a query and hands every row to scan.
func (r *AdminRepository) each(ctx context.Context, query, id string, scan func(*sql.Rows) error) error {
	rows, err := r.db.QueryContext(ctx, query, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Negotiation returns one negotiation; domain.ErrNegotiationNotFound when there is none.
func (r *AdminRepository) Negotiation(ctx context.Context, id string) (*domain.AdminNegotiationDetail, error) {
	n, err := scanAdminNegotiation(r.db.QueryRowContext(ctx, `SELECT `+adminNegotiationColumns+`
		FROM negotiations n JOIN users b ON b.id = n.buyer_id WHERE n.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNegotiationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read negotiation: %w", err)
	}
	d := &domain.AdminNegotiationDetail{AdminNegotiation: n}
	// The rounds and automatic countering only: the target and the ceiling are the buyer's.
	if err := r.db.QueryRowContext(ctx, `SELECT max_rounds, auto_counter FROM negotiation_mandates WHERE negotiation_id = $1 ORDER BY version DESC LIMIT 1`,
		n.ID).Scan(&d.MaxRounds, &d.AutoCounter); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("read mandate: %w", err)
	}
	err = r.each(ctx, `SELECT p.id, p.organization_id, org.display_name, p.listing_title, p.status, p.list_unit_minor, p.round, p.last_activity_at
		FROM negotiation_participants p JOIN organizations org ON org.id = p.organization_id
		WHERE p.negotiation_id = $1 ORDER BY p.created_at, p.id`, n.ID, func(rows *sql.Rows) error {
		var p domain.AdminNegotiationParticipant
		var at time.Time
		if err := rows.Scan(&p.ID, &p.OrganizationID, &p.SupplierName, &p.ListingTitle, &p.Status, &p.ListUnitMinor, &p.Round, &at); err != nil {
			return err
		}
		p.LastActivityAt = toUnix(at)
		d.Participants = append(d.Participants, p)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read participants: %w", err)
	}
	err = r.each(ctx, `SELECT participant_id, author, source, status, note, round, quantity, unit_minor, delivery_days, valid_until, created_at
		FROM negotiation_offers WHERE negotiation_id = $1 ORDER BY created_at, round, author DESC, id`, n.ID, func(rows *sql.Rows) error {
		var o domain.AdminNegotiationOffer
		var days sql.NullInt64
		var valid sql.NullTime
		var at time.Time
		if err := rows.Scan(&o.ParticipantID, &o.Author, &o.Source, &o.Status, &o.Note, &o.Round, &o.Quantity, &o.UnitMinor, &days, &valid, &at); err != nil {
			return err
		}
		if days.Valid {
			v := int(days.Int64)
			o.DeliveryDays = &v
		}
		if valid.Valid {
			o.ValidUntil = toUnix(valid.Time)
		}
		o.CreatedAt = toUnix(at)
		d.Offers = append(d.Offers, o)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read offers: %w", err)
	}
	err = r.each(ctx, `SELECT COALESCE(participant_id::text, ''), actor, kind, created_at FROM negotiation_events WHERE negotiation_id = $1 ORDER BY id`,
		n.ID, func(rows *sql.Rows) error {
			var e domain.AdminNegotiationEvent
			var at time.Time
			if err := rows.Scan(&e.ParticipantID, &e.Actor, &e.Kind, &at); err != nil {
				return err
			}
			e.CreatedAt = toUnix(at)
			d.Events = append(d.Events, e)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("read journal: %w", err)
	}
	err = r.each(ctx, `SELECT participant_id, channel, state, attempts, created_at FROM negotiation_messages
		WHERE negotiation_id = $1 AND direction = 'out' ORDER BY created_at, id`, n.ID, func(rows *sql.Rows) error {
		var m domain.AdminNegotiationMessage
		var at time.Time
		if err := rows.Scan(&m.ParticipantID, &m.Channel, &m.State, &m.Attempts, &at); err != nil {
			return err
		}
		m.CreatedAt = toUnix(at)
		d.Messages = append(d.Messages, m)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	return d, nil
}
