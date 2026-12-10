package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// ProcurementStore implements domain.ProcurementRepository.
type ProcurementStore struct{ db *sql.DB }

// NewProcurementStore creates a ProcurementStore.
func NewProcurementStore(db *sql.DB) *ProcurementStore { return &ProcurementStore{db: db} }

var procID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (s *ProcurementStore) Profile(ctx context.Context, organizationID string) (*domain.ProcProfile, error) {
	if !procID.MatchString(organizationID) {
		return nil, domain.ErrProcNotFound
	}
	p := domain.ProcProfile{OrganizationID: organizationID}
	err := s.db.QueryRowContext(ctx, `SELECT legal_name, rccm, id_nat, nif, address, min_quotes, min_response_hours, second_approval
		FROM procurement_profiles WHERE organization_id = $1`, organizationID).
		Scan(&p.LegalName, &p.RCCM, &p.IDNat, &p.NIF, &p.Address, &p.MinQuotes, &p.MinResponseHours, &p.SecondApproval)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProcNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the buying profile: %w", err)
	}
	return &p, nil
}

const saveProfile = `INSERT INTO procurement_profiles (organization_id, legal_name, rccm, id_nat, nif, address, min_quotes, min_response_hours, second_approval)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	ON CONFLICT (organization_id) DO UPDATE SET legal_name = $2, rccm = $3, id_nat = $4, nif = $5, address = $6, min_quotes = $7,
		min_response_hours = $8, second_approval = $9, updated_at = now()`

func (s *ProcurementStore) SaveProfile(ctx context.Context, p *domain.ProcProfile) error {
	_, err := s.db.ExecContext(ctx, saveProfile, p.OrganizationID, p.LegalName, p.RCCM, p.IDNat, p.NIF, p.Address, p.MinQuotes, p.MinResponseHours, p.SecondApproval)
	if err != nil {
		return fmt.Errorf("failed to save the buying profile: %w", err)
	}
	return nil
}

func (s *ProcurementStore) CreateCompany(ctx context.Context, ownerID, phone string, p *domain.ProcProfile) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organizations (type, legal_name, display_name, phone, country, address, status, verification_status)
		VALUES ('company', $1, $1, $2, 'CD', NULLIF($3, ''), 'active', 'unverified') RETURNING id`,
		p.LegalName, phone, p.Address).Scan(&p.OrganizationID); err != nil {
		return fmt.Errorf("failed to register the company: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO organization_members (organization_id, user_id, membership_role, status) VALUES ($1, $2, 'owner', 'active')`,
		p.OrganizationID, ownerID); err != nil {
		return fmt.Errorf("failed to add the owner: %w", err)
	}
	if _, err := tx.ExecContext(ctx, saveProfile, p.OrganizationID, p.LegalName, p.RCCM, p.IDNat, p.NIF, p.Address, p.MinQuotes, p.MinResponseHours, p.SecondApproval); err != nil {
		return fmt.Errorf("failed to save the buying profile: %w", err)
	}
	return tx.Commit()
}

func addEvent(ctx context.Context, tx *sql.Tx, requestID string, ev domain.ProcEvent) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO procurement_events (request_id, actor_id, kind, detail, created_at) VALUES ($1, $2, $3, $4, $5)`,
		requestID, ev.ActorID, ev.Kind, ev.Detail, ev.At)
	if err != nil {
		return fmt.Errorf("failed to journal: %w", err)
	}
	return nil
}

func addInvitation(ctx context.Context, tx *sql.Tx, inv *domain.ProcInvitation) error {
	err := tx.QueryRowContext(ctx, `INSERT INTO procurement_invitations (request_id, name, phone, invited_at) VALUES ($1, $2, $3, $4) RETURNING id`,
		inv.RequestID, inv.Name, inv.Phone, inv.InvitedAt).Scan(&inv.ID)
	if err != nil {
		return fmt.Errorf("failed to invite a supplier: %w", err)
	}
	return nil
}

func (s *ProcurementStore) Create(ctx context.Context, r *domain.ProcRequest, ev domain.ProcEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The profile row is locked so that two launches cannot take the same number.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM procurement_profiles WHERE organization_id = $1 FOR UPDATE`, r.OrganizationID); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM procurement_requests WHERE organization_id = $1 AND number LIKE $2`,
		r.OrganizationID, fmt.Sprintf("DP-%d-%%", r.CreatedAt.Year())).Scan(&n); err != nil {
		return err
	}
	r.Number = fmt.Sprintf("DP-%d-%04d", r.CreatedAt.Year(), n+1)
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO procurement_requests (organization_id, number, title, status, currency, delivery_place, delivery_date, budget_minor, conditions,
			min_quotes, second_approval, deadline, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::date, NULLIF($8, 0), $9, $10, $11, $12, $13, $14) RETURNING id`,
		r.OrganizationID, r.Number, r.Title, r.Status, r.Currency, r.DeliveryPlace, r.DeliveryDate, r.BudgetMinor, r.Conditions,
		r.MinQuotes, r.SecondApproval, r.Deadline, r.CreatedBy, r.CreatedAt).Scan(&r.ID); err != nil {
		return fmt.Errorf("failed to create the request: %w", err)
	}
	for i := range r.Lines {
		l := &r.Lines[i]
		if err := tx.QueryRowContext(ctx, `INSERT INTO procurement_lines (request_id, position, designation, quantity_x100, unit, specs)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, r.ID, l.Position, l.Designation, l.QuantityX100, l.Unit, l.Specs).Scan(&l.ID); err != nil {
			return fmt.Errorf("failed to write a line: %w", err)
		}
	}
	for i := range r.Invitations {
		r.Invitations[i].RequestID = r.ID
		if err := addInvitation(ctx, tx, &r.Invitations[i]); err != nil {
			return err
		}
	}
	if err := addEvent(ctx, tx, r.ID, ev); err != nil {
		return err
	}
	return tx.Commit()
}

const requestColumns = `id, organization_id, number, title, status, currency, delivery_place, COALESCE(to_char(delivery_date, 'YYYY-MM-DD'), ''),
	COALESCE(budget_minor, 0), conditions, min_quotes, second_approval, deadline, created_by, COALESCE(opened_by::text, ''), opened_at, derogation,
	COALESCE(awarded_invitation::text, ''), justification, COALESCE(awarded_by::text, ''), awarded_at, COALESCE(approved_by::text, ''), approved_at,
	cancel_reason, version, created_at`

func scanRequest(row rowScanner, more ...interface{}) (*domain.ProcRequest, error) {
	var r domain.ProcRequest
	var opened, awarded, approved sql.NullTime
	if err := row.Scan(append([]interface{}{&r.ID, &r.OrganizationID, &r.Number, &r.Title, &r.Status, &r.Currency, &r.DeliveryPlace, &r.DeliveryDate, &r.BudgetMinor,
		&r.Conditions, &r.MinQuotes, &r.SecondApproval, &r.Deadline, &r.CreatedBy, &r.OpenedBy, &opened, &r.Derogation, &r.AwardedInvitation,
		&r.Justification, &r.AwardedBy, &awarded, &r.ApprovedBy, &approved, &r.CancelReason, &r.Version, &r.CreatedAt}, more...)...); err != nil {
		return nil, err
	}
	when := func(t sql.NullTime) *time.Time {
		if !t.Valid {
			return nil
		}
		v := t.Time
		return &v
	}
	r.OpenedAt, r.AwardedAt, r.ApprovedAt = when(opened), when(awarded), when(approved)
	return &r, nil
}

const invitationColumns = `id, request_id, name, phone, declined_at, decline_reason, invited_at`

func (s *ProcurementStore) invitations(ctx context.Context, tail string, args ...interface{}) ([]domain.ProcInvitation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+invitationColumns+` FROM procurement_invitations `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to read invitations: %w", err)
	}
	defer rows.Close()
	var out []domain.ProcInvitation
	for rows.Next() {
		var i domain.ProcInvitation
		var declined sql.NullTime
		if err := rows.Scan(&i.ID, &i.RequestID, &i.Name, &i.Phone, &declined, &i.DeclineReason, &i.InvitedAt); err != nil {
			return nil, err
		}
		if declined.Valid {
			t := declined.Time
			i.DeclinedAt = &t
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *ProcurementStore) Get(ctx context.Context, id string) (*domain.ProcRequest, error) {
	if !procID.MatchString(id) {
		return nil, domain.ErrProcNotFound
	}
	r, err := scanRequest(s.db.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM procurement_requests WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProcNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the request: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, position, designation, quantity_x100, unit, specs FROM procurement_lines WHERE request_id = $1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l domain.ProcLine
		if err := rows.Scan(&l.ID, &l.Position, &l.Designation, &l.QuantityX100, &l.Unit, &l.Specs); err != nil {
			return nil, err
		}
		r.Lines = append(r.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	r.Invitations, err = s.invitations(ctx, `WHERE request_id = $1 ORDER BY invited_at, name`, id)
	return r, err
}

func (s *ProcurementStore) List(ctx context.Context, organizationID string) ([]domain.ProcRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+requestColumns+`,
		(SELECT count(*) FROM procurement_invitations i WHERE i.request_id = r.id),
		(SELECT count(DISTINCT q.invitation_id) FROM procurement_quotes q JOIN procurement_invitations i ON i.id = q.invitation_id WHERE i.request_id = r.id)
		FROM procurement_requests r WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 200`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("failed to list requests: %w", err)
	}
	defer rows.Close()
	var out []domain.ProcRequest
	for rows.Next() {
		var invited, answered int
		r, err := scanRequest(rows, &invited, &answered)
		if err != nil {
			return nil, err
		}
		r.Invited, r.Answered = invited, answered
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *ProcurementStore) Save(ctx context.Context, r *domain.ProcRequest, ev domain.ProcEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE procurement_requests SET status = $3, deadline = $4, opened_by = NULLIF($5, '')::uuid, opened_at = $6, derogation = $7,
			awarded_invitation = NULLIF($8, '')::uuid, justification = $9, awarded_by = NULLIF($10, '')::uuid, awarded_at = $11,
			approved_by = NULLIF($12, '')::uuid, approved_at = $13, cancel_reason = $14, version = version + 1
		WHERE id = $1 AND version = $2`,
		r.ID, r.Version, r.Status, r.Deadline, r.OpenedBy, r.OpenedAt, r.Derogation, r.AwardedInvitation, r.Justification, r.AwardedBy, r.AwardedAt,
		r.ApprovedBy, r.ApprovedAt, r.CancelReason)
	if err != nil {
		return fmt.Errorf("failed to save the request: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return domain.ErrProcChanged
	}
	if err := addEvent(ctx, tx, r.ID, ev); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.Version++
	return nil
}

func (s *ProcurementStore) AddInvitation(ctx context.Context, inv *domain.ProcInvitation, ev domain.ProcEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := addInvitation(ctx, tx, inv); err != nil {
		return err
	}
	if err := addEvent(ctx, tx, inv.RequestID, ev); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *ProcurementStore) Invitation(ctx context.Context, id string) (*domain.ProcInvitation, error) {
	if !procID.MatchString(id) {
		return nil, domain.ErrProcNotFound
	}
	list, err := s.invitations(ctx, `WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.ErrProcNotFound
	}
	return &list[0], nil
}

func (s *ProcurementStore) InvitationsByPhone(ctx context.Context, phone string) ([]domain.ProcInvitation, error) {
	return s.invitations(ctx, `WHERE phone = $1 ORDER BY invited_at DESC LIMIT 100`, phone)
}

func (s *ProcurementStore) Decline(ctx context.Context, invitationID, reason string, ev domain.ProcEvent, requestID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE procurement_invitations SET declined_at = $2, decline_reason = $3 WHERE id = $1 AND declined_at IS NULL`,
		invitationID, ev.At, reason); err != nil {
		return fmt.Errorf("failed to decline: %w", err)
	}
	if err := addEvent(ctx, tx, requestID, ev); err != nil {
		return err
	}
	return tx.Commit()
}

// AddQuote holds the request row while writing, so that a quote cannot land during or after the opening.
func (s *ProcurementStore) AddQuote(ctx context.Context, requestID string, q *domain.ProcQuote, now time.Time, ev domain.ProcEvent) error {
	lines, err := json.Marshal(q.Lines)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	var deadline time.Time
	if err := tx.QueryRowContext(ctx, `SELECT status, deadline FROM procurement_requests WHERE id = $1 FOR UPDATE`, requestID).Scan(&status, &deadline); err != nil {
		return err
	}
	if status != domain.ProcConsulting || !now.Before(deadline) {
		return domain.ErrProcState
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(revision), 0) + 1 FROM procurement_quotes WHERE invitation_id = $1`, q.InvitationID).Scan(&q.Revision); err != nil {
		return err
	}
	if q.Revision > 20 {
		return domain.ErrProcState
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO procurement_quotes (invitation_id, revision, submitted_by, supplier_name, rccm, id_nat, nif, lines, vat_bps, delivery_days,
			validity_days, payment_terms, note, subtotal_minor, vat_minor, total_minor, complete, submitted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		q.InvitationID, q.Revision, q.SubmittedBy, q.SupplierName, q.RCCM, q.IDNat, q.NIF, string(lines), q.VATBps, q.DeliveryDays,
		q.ValidityDays, q.PaymentTerms, q.Note, q.SubtotalMinor, q.VATMinor, q.TotalMinor, q.Complete, q.SubmittedAt); err != nil {
		return fmt.Errorf("failed to record the quote: %w", err)
	}
	if err := addEvent(ctx, tx, requestID, ev); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *ProcurementStore) Quotes(ctx context.Context, requestID string) ([]domain.ProcQuote, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (q.invitation_id) q.invitation_id, q.revision, q.submitted_by, q.supplier_name, q.rccm, q.id_nat, q.nif, q.lines, q.vat_bps,
			q.delivery_days, q.validity_days, q.payment_terms, q.note, q.subtotal_minor, q.vat_minor, q.total_minor, q.complete, q.submitted_at
		FROM procurement_quotes q JOIN procurement_invitations i ON i.id = q.invitation_id
		WHERE i.request_id = $1 ORDER BY q.invitation_id, q.revision DESC`, requestID)
	if err != nil {
		return nil, fmt.Errorf("failed to read quotes: %w", err)
	}
	defer rows.Close()
	var out []domain.ProcQuote
	for rows.Next() {
		var q domain.ProcQuote
		var lines []byte
		if err := rows.Scan(&q.InvitationID, &q.Revision, &q.SubmittedBy, &q.SupplierName, &q.RCCM, &q.IDNat, &q.NIF, &lines, &q.VATBps,
			&q.DeliveryDays, &q.ValidityDays, &q.PaymentTerms, &q.Note, &q.SubtotalMinor, &q.VATMinor, &q.TotalMinor, &q.Complete, &q.SubmittedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(lines, &q.Lines); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *ProcurementStore) Events(ctx context.Context, requestID string) ([]domain.ProcEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT actor_id, kind, detail, created_at FROM procurement_events WHERE request_id = $1 ORDER BY id`, requestID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the journal: %w", err)
	}
	defer rows.Close()
	var out []domain.ProcEvent
	for rows.Next() {
		var e domain.ProcEvent
		if err := rows.Scan(&e.ActorID, &e.Kind, &e.Detail, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
