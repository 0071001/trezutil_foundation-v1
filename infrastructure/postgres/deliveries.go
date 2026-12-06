package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/trezutil/trezutil/internal/domain"
)

// DeliveryStore is the PostgreSQL implementation of domain.DeliveryRepository.
type DeliveryStore struct{ db *sql.DB }

// NewDeliveryStore creates a DeliveryStore.
func NewDeliveryStore(db *sql.DB) *DeliveryStore { return &DeliveryStore{db: db} }

var _ domain.DeliveryRepository = (*DeliveryStore)(nil)

// ---- zones

const zoneColumns = `id, organization_id, name, fee_minor, currency, active, sort, created_at`

func scanZone(row interface{ Scan(...any) error }) (*domain.DeliveryZone, error) {
	var z domain.DeliveryZone
	var org sql.NullString
	if err := row.Scan(&z.ID, &org, &z.Name, &z.FeeMinor, &z.Currency, &z.Active, &z.Sort, &z.CreatedAt); err != nil {
		return nil, err
	}
	if org.Valid {
		z.OrganizationID = &org.String
	}
	return &z, nil
}

func (s *DeliveryStore) CreateZone(ctx context.Context, z *domain.DeliveryZone) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO delivery_zones (`+zoneColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		z.ID, z.OrganizationID, z.Name, z.FeeMinor, z.Currency, z.Active, z.Sort, z.CreatedAt)
	if err != nil {
		return fmt.Errorf("create delivery zone: %w", err)
	}
	return nil
}

func (s *DeliveryStore) UpdateZone(ctx context.Context, z *domain.DeliveryZone) error {
	res, err := s.db.ExecContext(ctx, `UPDATE delivery_zones SET name=$2, fee_minor=$3, currency=$4, active=$5, sort=$6 WHERE id=$1`,
		z.ID, z.Name, z.FeeMinor, z.Currency, z.Active, z.Sort)
	if err != nil {
		return fmt.Errorf("update delivery zone: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrDeliveryZoneNotFound
	}
	return nil
}

func (s *DeliveryStore) FindZone(ctx context.Context, id string) (*domain.DeliveryZone, error) {
	z, err := scanZone(s.db.QueryRowContext(ctx, `SELECT `+zoneColumns+` FROM delivery_zones WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDeliveryZoneNotFound
	}
	return z, err
}

func (s *DeliveryStore) listZones(ctx context.Context, where string, args ...any) ([]*domain.DeliveryZone, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+zoneColumns+` FROM delivery_zones WHERE `+where+` ORDER BY sort, name`, args...)
	if err != nil {
		return nil, fmt.Errorf("list delivery zones: %w", err)
	}
	defer rows.Close()
	var out []*domain.DeliveryZone
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

// ZonesFor returns the seller's own active zones, or the platform's when it defined none.
func (s *DeliveryStore) ZonesFor(ctx context.Context, orgID string) ([]*domain.DeliveryZone, error) {
	own, err := s.listZones(ctx, `organization_id = $1 AND active`, orgID)
	if err != nil || len(own) > 0 {
		return own, err
	}
	return s.listZones(ctx, `organization_id IS NULL AND active`)
}

// ListZones returns every zone (active or not) of a seller, or of the platform when orgID is nil.
func (s *DeliveryStore) ListZones(ctx context.Context, orgID *string) ([]*domain.DeliveryZone, error) {
	if orgID == nil {
		return s.listZones(ctx, `organization_id IS NULL`)
	}
	return s.listZones(ctx, `organization_id = $1`, *orgID)
}

// ---- settings

func (s *DeliveryStore) GetSettings(ctx context.Context, orgID string) (domain.DeliverySettings, error) {
	set := domain.DeliverySettings{OrganizationID: orgID}
	err := s.db.QueryRowContext(ctx, `SELECT offers, self_delivery, courier_allowed FROM delivery_settings WHERE organization_id=$1`, orgID).
		Scan(&set.Offers, &set.SelfDelivery, &set.CourierAllowed)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultDeliverySettings(orgID), nil
	}
	return set, err
}

func (s *DeliveryStore) SaveSettings(ctx context.Context, set domain.DeliverySettings) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO delivery_settings (organization_id, offers, self_delivery, courier_allowed, updated_at)
		VALUES ($1,$2,$3,$4,NOW()) ON CONFLICT (organization_id) DO UPDATE SET offers=$2, self_delivery=$3, courier_allowed=$4, updated_at=NOW()`,
		set.OrganizationID, set.Offers, set.SelfDelivery, set.CourierAllowed)
	if err != nil {
		return fmt.Errorf("save delivery settings: %w", err)
	}
	return nil
}

// ---- couriers

const courierColumns = `id, user_id, name, phone, vehicle, zone_ids, online, approved, deliveries_done, organization_id, created_at`

func scanCourier(row interface{ Scan(...any) error }) (*domain.Courier, error) {
	var c domain.Courier
	var vehicle string
	var org sql.NullString
	if err := row.Scan(&c.ID, &c.UserID, &c.Name, &c.Phone, &vehicle, pq.Array(&c.ZoneIDs), &c.Online, &c.Approved, &c.DeliveriesDone, &org, &c.CreatedAt); err != nil {
		return nil, err
	}
	c.Vehicle = domain.VehicleType(vehicle)
	if org.Valid {
		c.OrganizationID = &org.String
	}
	return &c, nil
}

func (s *DeliveryStore) CreateCourier(ctx context.Context, c *domain.Courier) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO couriers (`+courierColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		c.ID, c.UserID, c.Name, c.Phone, string(c.Vehicle), pq.Array(c.ZoneIDs), c.Online, c.Approved, c.DeliveriesDone, c.OrganizationID, c.CreatedAt)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return fmt.Errorf("%w: this person already has a courier profile", domain.ErrInvalidDelivery)
		}
		return fmt.Errorf("create courier: %w", err)
	}
	return nil
}

func (s *DeliveryStore) FindCourier(ctx context.Context, id string) (*domain.Courier, error) {
	c, err := scanCourier(s.db.QueryRowContext(ctx, `SELECT `+courierColumns+` FROM couriers WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrCourierNotFound
	}
	return c, err
}

func (s *DeliveryStore) FindCourierByUser(ctx context.Context, userID string) (*domain.Courier, error) {
	c, err := scanCourier(s.db.QueryRowContext(ctx, `SELECT `+courierColumns+` FROM couriers WHERE user_id=$1`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrCourierNotFound
	}
	return c, err
}

func (s *DeliveryStore) UpdateCourier(ctx context.Context, c *domain.Courier) error {
	res, err := s.db.ExecContext(ctx, `UPDATE couriers SET name=$2, phone=$3, vehicle=$4, zone_ids=$5, online=$6, approved=$7 WHERE id=$1`,
		c.ID, c.Name, c.Phone, string(c.Vehicle), pq.Array(c.ZoneIDs), c.Online, c.Approved)
	if err != nil {
		return fmt.Errorf("update courier: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrCourierNotFound
	}
	return nil
}

// ListCouriersOfOrganization returns the couriers working for a delivery company.
func (s *DeliveryStore) ListCouriersOfOrganization(ctx context.Context, orgID string) ([]*domain.Courier, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+courierColumns+` FROM couriers WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 500`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list organization couriers: %w", err)
	}
	defer rows.Close()
	var out []*domain.Courier
	for rows.Next() {
		c, err := scanCourier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *DeliveryStore) ListCouriers(ctx context.Context, approved *bool) ([]*domain.Courier, error) {
	q := `SELECT ` + courierColumns + ` FROM couriers`
	var args []any
	if approved != nil {
		q += ` WHERE approved = $1`
		args = append(args, *approved)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, fmt.Errorf("list couriers: %w", err)
	}
	defer rows.Close()
	var out []*domain.Courier
	for rows.Next() {
		c, err := scanCourier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- deliveries

const deliveryColumns = `id, order_id, organization_id, buyer_id, status, zone_id, zone_name, fee_minor, currency, address, receiver_name,
	receiver_phone, note, carrier, carrier_name, carrier_phone, courier_id, courier_payout, handover_attempts, failure_reason, version, created_at, updated_at`

func scanDelivery(row interface{ Scan(...any) error }) (*domain.Delivery, error) {
	var d domain.Delivery
	var status, carrier string
	var courier sql.NullString
	if err := row.Scan(&d.ID, &d.OrderID, &d.OrganizationID, &d.BuyerID, &status, &d.ZoneID, &d.ZoneName, &d.FeeMinor, &d.Currency, &d.Address,
		&d.ReceiverName, &d.ReceiverPhone, &d.Note, &carrier, &d.CarrierName, &d.CarrierPhone, &courier, &d.CourierPayout, &d.HandoverAttempts,
		&d.FailureReason, &d.Version, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	d.Status, d.Carrier = domain.DeliveryStatus(status), domain.Carrier(carrier)
	if courier.Valid {
		d.CourierID = &courier.String
	}
	return &d, nil
}

func (s *DeliveryStore) CreateDelivery(ctx context.Context, d *domain.Delivery) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO deliveries (`+deliveryColumns+`) VALUES
		($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)`,
		d.ID, d.OrderID, d.OrganizationID, d.BuyerID, string(d.Status), d.ZoneID, d.ZoneName, d.FeeMinor, d.Currency, d.Address, d.ReceiverName,
		d.ReceiverPhone, d.Note, string(d.Carrier), d.CarrierName, d.CarrierPhone, d.CourierID, d.CourierPayout, d.HandoverAttempts, d.FailureReason,
		d.Version, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return domain.ErrDeliveryAlreadyExists
		}
		return fmt.Errorf("create delivery: %w", err)
	}
	return nil
}

func (s *DeliveryStore) DeleteUnpaid(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM deliveries WHERE id=$1 AND status='PLACED'`, id); err != nil {
		return fmt.Errorf("delete delivery: %w", err)
	}
	return nil
}

func (s *DeliveryStore) one(ctx context.Context, where string, arg any) (*domain.Delivery, error) {
	d, err := scanDelivery(s.db.QueryRowContext(ctx, `SELECT `+deliveryColumns+` FROM deliveries WHERE `+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDeliveryNotFound
	}
	return d, err
}

func (s *DeliveryStore) FindDelivery(ctx context.Context, id string) (*domain.Delivery, error) {
	return s.one(ctx, `id=$1`, id)
}

func (s *DeliveryStore) FindDeliveryByOrder(ctx context.Context, orderID string) (*domain.Delivery, error) {
	return s.one(ctx, `order_id=$1`, orderID)
}

func (s *DeliveryStore) many(ctx context.Context, where string, limit int, args ...any) ([]*domain.Delivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT `+deliveryColumns+` FROM deliveries WHERE `+where+` ORDER BY created_at DESC LIMIT %d`, limit), args...)
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	defer rows.Close()
	var out []*domain.Delivery
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func statusStrings(in []domain.DeliveryStatus) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, string(s))
	}
	return out
}

func (s *DeliveryStore) ListForOrganization(ctx context.Context, orgID string, statuses []domain.DeliveryStatus, limit int) ([]*domain.Delivery, error) {
	if len(statuses) == 0 {
		return s.many(ctx, `organization_id=$1`, limit, orgID)
	}
	return s.many(ctx, `organization_id=$1 AND status = ANY($2)`, limit, orgID, pq.Array(statusStrings(statuses)))
}

func (s *DeliveryStore) ListForBuyer(ctx context.Context, buyerID string, limit int) ([]*domain.Delivery, error) {
	return s.many(ctx, `buyer_id=$1`, limit, buyerID)
}

func (s *DeliveryStore) Board(ctx context.Context, zoneIDs []string, limit int) ([]*domain.Delivery, error) {
	if len(zoneIDs) == 0 {
		return nil, nil
	}
	return s.many(ctx, `status='SEEKING_COURIER' AND zone_id = ANY($1)`, limit, pq.Array(zoneIDs))
}

func (s *DeliveryStore) ListForCourier(ctx context.Context, courierID string, activeOnly bool, limit int) ([]*domain.Delivery, error) {
	if activeOnly {
		return s.many(ctx, `courier_id=$1 AND status IN ('ASSIGNED','IN_TRANSIT')`, limit, courierID)
	}
	return s.many(ctx, `courier_id=$1`, limit, courierID)
}

// Move changes the status only when the delivery still has the expected one.
func (s *DeliveryStore) Move(ctx context.Context, id string, from, to domain.DeliveryStatus, set domain.DeliveryChange, now time.Time) (bool, error) {
	sets := []string{"status=$3", "version=version+1", "updated_at=$4"}
	args := []any{id, string(from), string(to), now}
	add := func(col string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s=$%d", col, len(args)))
	}
	if set.Carrier != "" {
		add("carrier", string(set.Carrier))
	}
	if set.CarrierName != nil {
		add("carrier_name", *set.CarrierName)
	}
	if set.CarrierPhone != nil {
		add("carrier_phone", *set.CarrierPhone)
	}
	if set.FailureReason != nil {
		add("failure_reason", *set.FailureReason)
	}
	if set.ClearCourier {
		sets = append(sets, "courier_id=NULL", "courier_payout=0", "carrier=''")
	}
	if to == domain.ParcelSeekingCourier {
		sets = append(sets, "board_alerted_at=NULL") // a request put back on the board is announced again
	}
	res, err := s.db.ExecContext(ctx, `UPDATE deliveries SET `+strings.Join(sets, ", ")+` WHERE id=$1 AND status=$2`, args...)
	if err != nil {
		return false, fmt.Errorf("move delivery: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if to == domain.ParcelDelivered {
		// A delivered parcel counts for its courier.
		if _, err := s.db.ExecContext(ctx, `UPDATE couriers SET deliveries_done = deliveries_done + 1 WHERE id = (SELECT courier_id FROM deliveries WHERE id=$1)`, id); err != nil {
			return true, fmt.Errorf("count courier delivery: %w", err)
		}
	}
	return true, nil
}

// Claim gives a delivery on the board to a courier. The courier's open deliveries are counted under an advisory lock
// so two claims by the same courier cannot both pass the limit.
func (s *DeliveryStore) Claim(ctx context.Context, id, courierID string, payoutMinor int64, maxOpen int, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "courier:"+courierID); err != nil {
		return false, err
	}
	var open int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM deliveries WHERE courier_id=$1 AND status IN ('ASSIGNED','IN_TRANSIT')`, courierID).Scan(&open); err != nil {
		return false, err
	}
	if open >= maxOpen {
		return false, domain.ErrCourierBusy
	}
	res, err := tx.ExecContext(ctx, `UPDATE deliveries SET status='ASSIGNED', carrier='COURIER', courier_id=$2, courier_payout=$3, version=version+1, updated_at=$4
		WHERE id=$1 AND status='SEEKING_COURIER' AND courier_id IS NULL`, id, courierID, payoutMinor, now)
	if err != nil {
		return false, fmt.Errorf("claim delivery: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	return true, tx.Commit()
}

// NoteHandoverAttempt counts a wrong code atomically and returns the attempts so far.
func (s *DeliveryStore) NoteHandoverAttempt(ctx context.Context, id string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `UPDATE deliveries SET handover_attempts = handover_attempts + 1, updated_at = NOW() WHERE id=$1 RETURNING handover_attempts`, id).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrDeliveryNotFound
	}
	return n, err
}

func (s *DeliveryStore) PendingBuyerNotices(ctx context.Context, limit int) ([]*domain.Delivery, error) {
	return s.many(ctx, `status IN ('ASSIGNED','IN_TRANSIT','DELIVERED','FAILED','CANCELLED') AND notified_status <> status AND updated_at > NOW() - INTERVAL '24 hours'`, limit)
}

func (s *DeliveryStore) MarkBuyerNotified(ctx context.Context, id string, status domain.DeliveryStatus) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE deliveries SET notified_status=$2 WHERE id=$1`, id, string(status)); err != nil {
		return fmt.Errorf("mark delivery notified: %w", err)
	}
	return nil
}

func (s *DeliveryStore) PendingBoardAlerts(ctx context.Context, limit int) ([]*domain.Delivery, error) {
	return s.many(ctx, `status='SEEKING_COURIER' AND board_alerted_at IS NULL`, limit)
}

func (s *DeliveryStore) MarkBoardAlerted(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE deliveries SET board_alerted_at=NOW() WHERE id=$1`, id); err != nil {
		return fmt.Errorf("mark board alerted: %w", err)
	}
	return nil
}

func (s *DeliveryStore) OnlineCouriersFor(ctx context.Context, zoneID string, limit int) ([]*domain.Courier, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT `+courierColumns+` FROM couriers WHERE online AND approved AND $1 = ANY(zone_ids) ORDER BY deliveries_done DESC LIMIT %d`, limit), zoneID)
	if err != nil {
		return nil, fmt.Errorf("list online couriers: %w", err)
	}
	defer rows.Close()
	var out []*domain.Courier
	for rows.Next() {
		c, err := scanCourier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *DeliveryStore) ActiveForBuyer(ctx context.Context, buyerID string) (*domain.Delivery, error) {
	list, err := s.many(ctx, `buyer_id=$1 AND status NOT IN ('DELIVERED','CANCELLED')`, 1, buyerID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.ErrDeliveryNotFound
	}
	return list[0], nil
}

func (s *DeliveryStore) SavePosition(ctx context.Context, p domain.DeliveryPosition) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO delivery_positions (delivery_id, party, latitude, longitude, accuracy_m, recorded_at) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (delivery_id, party) DO UPDATE SET latitude=$3, longitude=$4, accuracy_m=$5, recorded_at=$6`,
		p.DeliveryID, p.Party, p.Latitude, p.Longitude, p.AccuracyM, p.At)
	if err != nil {
		return fmt.Errorf("save delivery position: %w", err)
	}
	return nil
}

func (s *DeliveryStore) Positions(ctx context.Context, deliveryID string) ([]domain.DeliveryPosition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT delivery_id, party, latitude, longitude, accuracy_m, recorded_at FROM delivery_positions WHERE delivery_id=$1`, deliveryID)
	if err != nil {
		return nil, fmt.Errorf("list delivery positions: %w", err)
	}
	defer rows.Close()
	var out []domain.DeliveryPosition
	for rows.Next() {
		var p domain.DeliveryPosition
		if err := rows.Scan(&p.DeliveryID, &p.Party, &p.Latitude, &p.Longitude, &p.AccuracyM, &p.At); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *DeliveryStore) ClearPositions(ctx context.Context, deliveryID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM delivery_positions WHERE delivery_id=$1`, deliveryID); err != nil {
		return fmt.Errorf("clear delivery positions: %w", err)
	}
	return nil
}

func (s *DeliveryStore) AddEvent(ctx context.Context, e *domain.DeliveryEvent) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO delivery_events (id, delivery_id, kind, actor_id, note, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		e.ID, e.DeliveryID, e.Kind, e.ActorID, e.Note, e.CreatedAt); err != nil {
		return fmt.Errorf("add delivery event: %w", err)
	}
	return nil
}

func (s *DeliveryStore) Events(ctx context.Context, deliveryID string) ([]*domain.DeliveryEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, delivery_id, kind, actor_id, note, created_at FROM delivery_events WHERE delivery_id=$1 ORDER BY created_at, id`, deliveryID)
	if err != nil {
		return nil, fmt.Errorf("list delivery events: %w", err)
	}
	defer rows.Close()
	var out []*domain.DeliveryEvent
	for rows.Next() {
		var e domain.DeliveryEvent
		if err := rows.Scan(&e.ID, &e.DeliveryID, &e.Kind, &e.ActorID, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}
