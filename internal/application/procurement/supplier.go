package procurement

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/trezutil/trezutil/internal/application/sellerorders"
	"github.com/trezutil/trezutil/internal/domain"
)

// The supplier's side: whoever holds the invited number sees the request, and only it, and quotes.

// SupplierView is a consultation as one supplier sees it: no budget, no competitor, only their own quote.
type SupplierView struct {
	Invitation domain.ProcInvitation
	Buyer      string
	Number     string
	Title      string
	Currency   string
	Place      string
	Date       string
	Conditions string
	Deadline   time.Time
	Open       bool // quotes are still received
	Result     string // "", "selected" or "not_selected" once awarded, "cancelled"
	Lines      []domain.ProcLine
	Quote      *domain.ProcQuote
}

// invited loads an invitation for the account holding its number.
func (s *Service) invited(ctx context.Context, userID, invitationID string) (*domain.ProcInvitation, *domain.ProcRequest, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	inv, err := s.repo.Invitation(ctx, invitationID)
	if err != nil {
		return nil, nil, err
	}
	if n := sellerorders.Number(u.Phone); n == "" || n != inv.Phone {
		return nil, nil, domain.ErrProcNotFound
	}
	r, err := s.repo.Get(ctx, inv.RequestID)
	if err != nil {
		return nil, nil, err
	}
	if role, err := s.orgs.GetMemberRole(ctx, r.OrganizationID, userID); err == nil && role != "" {
		return nil, nil, domain.ErrProcNotFound // never a quote from inside the buying organization
	}
	return inv, r, nil
}

func (s *Service) supplierView(ctx context.Context, inv domain.ProcInvitation, r *domain.ProcRequest) (*SupplierView, error) {
	v := &SupplierView{Invitation: inv, Number: r.Number, Title: r.Title, Currency: r.Currency, Place: r.DeliveryPlace, Date: r.DeliveryDate,
		Conditions: r.Conditions, Deadline: r.Deadline, Lines: r.Lines,
		Open: r.Status == domain.ProcConsulting && s.now().Before(r.Deadline) && inv.DeclinedAt == nil}
	if p, err := s.repo.Profile(ctx, r.OrganizationID); err == nil {
		v.Buyer = p.LegalName
	}
	switch r.Status {
	case domain.ProcAwarded:
		v.Result = "not_selected"
		if r.AwardedInvitation == inv.ID {
			v.Result = "selected"
		}
	case domain.ProcCancelled:
		v.Result = "cancelled"
	}
	quotes, err := s.repo.Quotes(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	for i := range quotes {
		if quotes[i].InvitationID == inv.ID {
			v.Quote = &quotes[i]
		}
	}
	return v, nil
}

// Received lists the consultations addressed to the caller's number.
func (s *Service) Received(ctx context.Context, userID string) ([]SupplierView, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	n := sellerorders.Number(u.Phone)
	if n == "" {
		return nil, nil
	}
	invs, err := s.repo.InvitationsByPhone(ctx, n)
	if err != nil {
		return nil, err
	}
	var out []SupplierView
	for _, inv := range invs {
		r, err := s.repo.Get(ctx, inv.RequestID)
		if err != nil {
			return nil, err
		}
		if role, err := s.orgs.GetMemberRole(ctx, r.OrganizationID, userID); err == nil && role != "" {
			continue
		}
		v, err := s.supplierView(ctx, inv, r)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

// Invitation returns one consultation to its supplier.
func (s *Service) Invitation(ctx context.Context, userID, invitationID string) (*SupplierView, error) {
	inv, r, err := s.invited(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	return s.supplierView(ctx, *inv, r)
}

// maxUnitMinor bounds a unit price so that no total can overflow.
const maxUnitMinor = 1_000_000_000_000

// Submit records a pro forma, or a new revision of it, until the deadline. Amounts are computed here.
func (s *Service) Submit(ctx context.Context, userID, invitationID string, q domain.ProcQuote) (*domain.ProcQuote, error) {
	inv, r, err := s.invited(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if r.Status != domain.ProcConsulting || !now.Before(r.Deadline) || inv.DeclinedAt != nil {
		return nil, domain.ErrProcState
	}
	q.InvitationID, q.SubmittedBy, q.SubmittedAt = inv.ID, userID, now
	q.SupplierName, q.RCCM, q.IDNat, q.NIF = clip(q.SupplierName, 255), clip(q.RCCM, 60), clip(q.IDNat, 60), clip(q.NIF, 60)
	q.PaymentTerms, q.Note = clip(q.PaymentTerms, 500), clip(q.Note, 1000)
	switch {
	case q.SupplierName == "":
		return nil, invalid("supplier_name", "required")
	case q.VATBps < 0 || q.VATBps > 5000:
		return nil, invalid("vat", "between 0 and 50 %")
	case q.DeliveryDays < 0 || q.DeliveryDays > 730:
		return nil, invalid("delivery_days", "between 0 and 730")
	case q.ValidityDays < 1 || q.ValidityDays > 365:
		return nil, invalid("validity_days", "between 1 and 365")
	}
	answers := map[string]domain.ProcQuoteLine{}
	for _, l := range q.Lines {
		answers[l.LineID] = l
	}
	q.Lines, q.SubtotalMinor, q.Complete = nil, 0, true
	supplied := 0
	for _, line := range r.Lines {
		a, ok := answers[line.ID]
		a.LineID, a.Note = line.ID, clip(a.Note, 300)
		if !ok || !a.Supplied {
			a.Supplied, a.UnitMinor, q.Complete = false, 0, false
			q.Lines = append(q.Lines, a)
			continue
		}
		if a.UnitMinor <= 0 || a.UnitMinor > maxUnitMinor {
			return nil, invalid("lines", fmt.Sprintf("line %d: a unit price", line.Position))
		}
		amount := LineTotal(a.UnitMinor, line.QuantityX100)
		if amount < 0 || q.SubtotalMinor > math.MaxInt64/4-amount {
			return nil, invalid("lines", "the total is too large")
		}
		q.SubtotalMinor += amount
		supplied++
		q.Lines = append(q.Lines, a)
	}
	if supplied == 0 {
		return nil, invalid("lines", "price at least one line, or decline")
	}
	q.VATMinor = (q.SubtotalMinor*int64(q.VATBps) + 5000) / 10000
	q.TotalMinor = q.SubtotalMinor + q.VATMinor
	if err := s.repo.AddQuote(ctx, r.ID, &q, now, domain.ProcEvent{ActorID: userID, Kind: "quote_received", Detail: inv.Name, At: now}); err != nil {
		return nil, err
	}
	return &q, nil
}

// LineTotal is the unit price times a quantity in hundredths, rounded to the nearest minor unit.
func LineTotal(unitMinor, quantityX100 int64) int64 {
	if quantityX100 != 0 && unitMinor > (math.MaxInt64-50)/quantityX100 {
		return -1
	}
	return (unitMinor*quantityX100 + 50) / 100
}

// Decline says the supplier will not quote.
func (s *Service) Decline(ctx context.Context, userID, invitationID, reason string) error {
	inv, r, err := s.invited(ctx, userID, invitationID)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcConsulting || !s.now().Before(r.Deadline) || inv.DeclinedAt != nil {
		return domain.ErrProcState
	}
	quotes, err := s.repo.Quotes(ctx, r.ID)
	if err != nil {
		return err
	}
	for _, q := range quotes {
		if q.InvitationID == inv.ID {
			return domain.ErrProcState // a quote given stays; it can only be revised
		}
	}
	return s.repo.Decline(ctx, inv.ID, clip(reason, 500), domain.ProcEvent{ActorID: userID, Kind: "declined", Detail: inv.Name, At: s.now()}, r.ID)
}
