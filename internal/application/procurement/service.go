// Package procurement is company buying with sealed pro forma quotes.
//
// What the code guarantees:
//   - no amount of any quote is returned to the buyer before the request is opened, and it cannot be opened before the
//     deadline, nor under the minimum number of quotes without a written reason;
//   - a quote is accepted only from an account holding the invited phone number, never from the buying organization;
//   - a supplier never sees the budget, the other suppliers or their quotes;
//   - an award that is not the cheapest complete quote, or made under the minimum, needs a written justification;
//   - when a second approval applies, the person who awarded cannot approve.
package procurement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/trezutil/trezutil/internal/application/sellerorders"
	"github.com/trezutil/trezutil/internal/domain"
)

// Users reads accounts.
type Users interface {
	FindByID(ctx context.Context, id string) (*domain.User, error)
}

// Orgs reads organizations and memberships.
type Orgs interface {
	FindByID(ctx context.Context, id string) (*domain.Organization, error)
	GetMemberRole(ctx context.Context, organizationID, userID string) (domain.OrganizationRole, error)
	GetMembers(ctx context.Context, organizationID string) ([]domain.OrganizationMember, error)
	FindMembershipsByUserID(ctx context.Context, userID string) ([]domain.OrganizationMember, error)
}

// Service applies the rules.
type Service struct {
	repo  domain.ProcurementRepository
	users Users
	orgs  Orgs
	now   func() time.Time
}

// New builds the service.
func New(repo domain.ProcurementRepository, users Users, orgs Orgs) *Service {
	return &Service{repo: repo, users: users, orgs: orgs, now: time.Now}
}

// WithClock sets the clock, for tests.
func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

// ValidationError names what is wrong.
type ValidationError struct{ Field, Reason string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Reason }
func (e *ValidationError) Unwrap() error { return domain.ErrProcInvalid }

func invalid(field, reason string) error { return &ValidationError{Field: field, Reason: reason} }

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// What a member may do, from their role in the organization.
const (
	canRead = iota + 1
	canBuy  // launch, open, award
	canRule // approve, change the buying rules
)

func rank(role domain.OrganizationRole) int {
	switch role {
	case domain.OrganizationRoleOwner, domain.OrganizationRoleAdmin:
		return canRule
	case domain.OrganizationRoleManager, domain.OrganizationRoleOperations:
		return canBuy
	case domain.OrganizationRoleStaff, domain.OrganizationRoleAccountant:
		return canRead
	}
	return 0
}

func (s *Service) user(ctx context.Context, userID string) (*domain.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil || u == nil || u.IsSuspended() {
		return nil, domain.ErrInsufficientPermissions
	}
	return u, nil
}

// role is the caller's role in the organization, from active memberships only.
func (s *Service) role(ctx context.Context, userID, organizationID string) domain.OrganizationRole {
	members, err := s.orgs.FindMembershipsByUserID(ctx, userID)
	if err != nil {
		return ""
	}
	for _, m := range members {
		if m.OrganizationID == organizationID {
			return m.Role
		}
	}
	return ""
}

// need checks the member's level; someone outside the organization is told nothing exists.
func (s *Service) need(ctx context.Context, userID, organizationID string, level int) error {
	if _, err := s.user(ctx, userID); err != nil {
		return err
	}
	role := s.role(ctx, userID, organizationID)
	if rank(role) == 0 {
		return domain.ErrProcNotFound
	}
	if rank(role) < level {
		return domain.ErrInsufficientPermissions
	}
	return nil
}

// Company is one of the caller's organizations, with its buying profile once it has one.
type Company struct {
	OrganizationID string
	Name           string
	Role           domain.OrganizationRole
	Profile        *domain.ProcProfile
}

// Companies lists the caller's organizations.
func (s *Service) Companies(ctx context.Context, userID string) ([]Company, error) {
	if _, err := s.user(ctx, userID); err != nil {
		return nil, err
	}
	members, err := s.orgs.FindMembershipsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []Company
	for _, m := range members {
		if rank(m.Role) == 0 {
			continue
		}
		org, err := s.orgs.FindByID(ctx, m.OrganizationID)
		if err != nil {
			return nil, err
		}
		c := Company{OrganizationID: m.OrganizationID, Name: org.DisplayName, Role: m.Role}
		p, err := s.repo.Profile(ctx, m.OrganizationID)
		if err != nil && !errors.Is(err, domain.ErrProcNotFound) {
			return nil, err
		}
		c.Profile = p
		out = append(out, c)
	}
	return out, nil
}

// SaveProfile enables or updates buying for an organization; with no organization, a new company is registered.
func (s *Service) SaveProfile(ctx context.Context, userID string, p domain.ProcProfile) (*domain.ProcProfile, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	p.LegalName, p.Address = clip(p.LegalName, 255), clip(p.Address, 500)
	p.RCCM, p.IDNat, p.NIF = clip(p.RCCM, 60), clip(p.IDNat, 60), clip(p.NIF, 60)
	if p.MinQuotes == 0 {
		p.MinQuotes = 3
	}
	if p.MinResponseHours == 0 {
		p.MinResponseHours = 72
	}
	switch {
	case p.LegalName == "":
		return nil, invalid("legal_name", "required")
	case p.MinQuotes < 1 || p.MinQuotes > 10:
		return nil, invalid("min_quotes", "between 1 and 10")
	case p.MinResponseHours < 1 || p.MinResponseHours > 720:
		return nil, invalid("min_response_hours", "between 1 and 720")
	}
	if p.OrganizationID == "" {
		mine, err := s.Companies(ctx, userID)
		if err != nil {
			return nil, err
		}
		if len(mine) >= 5 {
			return nil, invalid("organization", "this account already belongs to several organizations")
		}
		if err := s.repo.CreateCompany(ctx, userID, u.Phone, &p); err != nil {
			return nil, err
		}
		return &p, nil
	}
	if err := s.need(ctx, userID, p.OrganizationID, canRule); err != nil {
		return nil, err
	}
	if err := s.repo.SaveProfile(ctx, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Invitee is a supplier to consult.
type Invitee struct{ Name, Phone string }

// Draft is a request to launch.
type Draft struct {
	OrganizationID string
	Title          string
	Currency       string
	DeliveryPlace  string
	DeliveryDate   string
	BudgetMinor    int64
	Conditions     string
	Deadline       time.Time
	Lines          []domain.ProcLine
	Invitees       []Invitee
}

// invitee checks one supplier: a whole international number that is not a member of the buying organization.
func (s *Service) invitee(ctx context.Context, buyers map[string]bool, in Invitee) (domain.ProcInvitation, error) {
	inv := domain.ProcInvitation{Name: clip(in.Name, 255), Phone: sellerorders.Number(in.Phone), InvitedAt: s.now()}
	if inv.Name == "" {
		return inv, invalid("suppliers", "each supplier needs a name")
	}
	if inv.Phone == "" || len(inv.Phone) > 15 {
		return inv, invalid("suppliers", "a complete phone number is needed for "+inv.Name)
	}
	if buyers[inv.Phone] {
		return inv, invalid("suppliers", "a member of your organization cannot be consulted: "+inv.Name)
	}
	return inv, nil
}

// memberPhones are the numbers of the buying organization, none of which may be consulted.
func (s *Service) memberPhones(ctx context.Context, organizationID string) (map[string]bool, error) {
	members, err := s.orgs.GetMembers(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range members {
		u, err := s.users.FindByID(ctx, m.UserID)
		if err != nil {
			return nil, err
		}
		if n := sellerorders.Number(u.Phone); n != "" {
			out[n] = true
		}
	}
	return out, nil
}

// Launch opens a consultation: the suppliers can answer from this moment.
func (s *Service) Launch(ctx context.Context, userID string, d Draft) (*domain.ProcRequest, error) {
	if err := s.need(ctx, userID, d.OrganizationID, canBuy); err != nil {
		return nil, err
	}
	p, err := s.repo.Profile(ctx, d.OrganizationID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	r := &domain.ProcRequest{OrganizationID: d.OrganizationID, Title: clip(d.Title, 200), Status: domain.ProcConsulting,
		Currency: strings.ToUpper(strings.TrimSpace(d.Currency)), DeliveryPlace: clip(d.DeliveryPlace, 300), DeliveryDate: strings.TrimSpace(d.DeliveryDate),
		BudgetMinor: d.BudgetMinor, Conditions: clip(d.Conditions, 2000), MinQuotes: p.MinQuotes, SecondApproval: p.SecondApproval,
		Deadline: d.Deadline.UTC(), CreatedBy: userID, Version: 1, CreatedAt: now}
	switch {
	case r.Title == "":
		return nil, invalid("title", "required")
	case r.Currency != "USD" && r.Currency != "CDF":
		return nil, invalid("currency", "USD or CDF")
	case r.BudgetMinor < 0:
		return nil, invalid("budget", "a positive amount")
	case r.Deadline.Before(now.Add(time.Duration(p.MinResponseHours)*time.Hour - 5*time.Minute)):
		return nil, invalid("deadline", fmt.Sprintf("your rules give suppliers at least %d hours", p.MinResponseHours))
	case r.Deadline.After(now.Add(90 * 24 * time.Hour)):
		return nil, invalid("deadline", "within 90 days")
	case len(d.Lines) == 0 || len(d.Lines) > 50:
		return nil, invalid("lines", "between 1 and 50 lines")
	case len(d.Invitees) < p.MinQuotes:
		return nil, invalid("suppliers", fmt.Sprintf("your rules require at least %d suppliers", p.MinQuotes))
	case len(d.Invitees) > 20:
		return nil, invalid("suppliers", "at most 20 suppliers")
	}
	if r.DeliveryDate != "" {
		if _, err := time.Parse("2006-01-02", r.DeliveryDate); err != nil {
			return nil, invalid("delivery_date", "a date")
		}
	}
	for i, l := range d.Lines {
		l.Position, l.Designation, l.Unit, l.Specs = i+1, clip(l.Designation, 300), clip(l.Unit, 40), clip(l.Specs, 1000)
		if l.Designation == "" || l.QuantityX100 <= 0 || l.QuantityX100 > 100_000_000 {
			return nil, invalid("lines", "each line needs a designation and a quantity")
		}
		r.Lines = append(r.Lines, l)
	}
	buyers, err := s.memberPhones(ctx, d.OrganizationID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, in := range d.Invitees {
		inv, err := s.invitee(ctx, buyers, in)
		if err != nil {
			return nil, err
		}
		if seen[inv.Phone] {
			return nil, invalid("suppliers", "the same number is listed twice")
		}
		seen[inv.Phone] = true
		r.Invitations = append(r.Invitations, inv)
	}
	if err := s.repo.Create(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "launched", Detail: fmt.Sprintf("%d fournisseurs consultés, échéance %s", len(r.Invitations), when(r.Deadline)), At: now}); err != nil {
		return nil, err
	}
	return r, nil
}

// when writes a time in the journal, which is kept and printed in French, in universal time.
func when(t time.Time) string { return t.UTC().Format("02/01/2006 15:04") + " UTC" }

// Response says where one supplier stands. Quote is only set once the request is opened.
type Response struct {
	Invitation domain.ProcInvitation
	Answered   bool
	AnsweredAt *time.Time
	Quote      *domain.ProcQuote
}

// View is a request as the buying organization sees it.
type View struct {
	Request   domain.ProcRequest
	Responses []Response
	Events    []domain.ProcEvent
	Cheapest  string // invitation of the cheapest complete quote, once opened
	Level     int    // 1 read, 2 buy, 3 approve
	Names     map[string]string
}

// revealed: quotes are shown only after an opening.
func revealed(r *domain.ProcRequest) bool { return r.OpenedAt != nil }

func cheapest(quotes []domain.ProcQuote) string {
	best, id := int64(0), ""
	for _, q := range quotes {
		if q.Complete && (id == "" || q.TotalMinor < best) {
			best, id = q.TotalMinor, q.InvitationID
		}
	}
	return id
}

func (s *Service) mine(ctx context.Context, userID, requestID string, level int) (*domain.ProcRequest, error) {
	r, err := s.repo.Get(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if err := s.need(ctx, userID, r.OrganizationID, level); err != nil {
		return nil, err
	}
	return r, nil
}

// List returns the organization's consultations.
func (s *Service) List(ctx context.Context, userID, organizationID string) ([]domain.ProcRequest, error) {
	if err := s.need(ctx, userID, organizationID, canRead); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, organizationID)
}

// Get returns a consultation to a member of the buying organization.
func (s *Service) Get(ctx context.Context, userID, requestID string) (*View, error) {
	r, err := s.mine(ctx, userID, requestID, canRead)
	if err != nil {
		return nil, err
	}
	quotes, err := s.repo.Quotes(ctx, requestID)
	if err != nil {
		return nil, err
	}
	events, err := s.repo.Events(ctx, requestID)
	if err != nil {
		return nil, err
	}
	v := &View{Request: *r, Events: events, Level: rank(s.role(ctx, userID, r.OrganizationID)), Names: map[string]string{}}
	for _, id := range []string{r.CreatedBy, r.OpenedBy, r.AwardedBy, r.ApprovedBy} {
		if id == "" || v.Names[id] != "" {
			continue
		}
		if u, err := s.users.FindByID(ctx, id); err == nil {
			// With the number: a new account has no name of its own yet, and the minutes must say who acted.
			v.Names[id] = strings.TrimSpace(u.DisplayName + " (" + u.Phone + ")")
		}
	}
	by := map[string]domain.ProcQuote{}
	for _, q := range quotes {
		by[q.InvitationID] = q
	}
	for _, inv := range r.Invitations {
		res := Response{Invitation: inv}
		if q, ok := by[inv.ID]; ok {
			at := q.SubmittedAt
			res.Answered, res.AnsweredAt = true, &at
			if revealed(r) {
				qq := q
				res.Quote = &qq
			}
		}
		v.Responses = append(v.Responses, res)
	}
	if revealed(r) {
		v.Cheapest = cheapest(quotes)
	}
	return v, nil
}

// Extend moves the deadline later, only while nothing has been revealed.
func (s *Service) Extend(ctx context.Context, userID, requestID string, deadline time.Time) error {
	r, err := s.mine(ctx, userID, requestID, canBuy)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcConsulting {
		return domain.ErrProcState
	}
	if !deadline.After(r.Deadline) || !deadline.After(s.now()) || deadline.After(s.now().Add(90*24*time.Hour)) {
		return invalid("deadline", "later than the present one, within 90 days")
	}
	r.Deadline = deadline.UTC()
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "extended", Detail: "nouvelle échéance " + when(r.Deadline), At: s.now()})
}

// Invite adds a supplier while quotes are being received.
func (s *Service) Invite(ctx context.Context, userID, requestID string, in Invitee) error {
	r, err := s.mine(ctx, userID, requestID, canBuy)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcConsulting || len(r.Invitations) >= 20 {
		return domain.ErrProcState
	}
	buyers, err := s.memberPhones(ctx, r.OrganizationID)
	if err != nil {
		return err
	}
	inv, err := s.invitee(ctx, buyers, in)
	if err != nil {
		return err
	}
	for _, x := range r.Invitations {
		if x.Phone == inv.Phone {
			return invalid("suppliers", "this number is already consulted")
		}
	}
	inv.RequestID = r.ID
	return s.repo.AddInvitation(ctx, &inv, domain.ProcEvent{ActorID: userID, Kind: "invited", Detail: inv.Name, At: s.now()})
}

// Open reveals the quotes, after the deadline. Under the minimum, only with a written reason.
func (s *Service) Open(ctx context.Context, userID, requestID, derogation string) error {
	r, err := s.mine(ctx, userID, requestID, canBuy)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcConsulting {
		return domain.ErrProcState
	}
	now := s.now()
	if now.Before(r.Deadline) {
		return invalid("deadline", "the quotes stay sealed until the deadline")
	}
	quotes, err := s.repo.Quotes(ctx, requestID)
	if err != nil {
		return err
	}
	derogation = clip(derogation, 1000)
	if len(quotes) == 0 {
		return invalid("quotes", "no quote was received: extend the deadline or cancel")
	}
	if len(quotes) < r.MinQuotes {
		if utf8.RuneCountInString(derogation) < 15 {
			return invalid("derogation", fmt.Sprintf("only %d of %d quotes: extend the deadline, or write why you open anyway", len(quotes), r.MinQuotes))
		}
		r.Derogation = derogation
	}
	r.Status, r.OpenedBy, r.OpenedAt = domain.ProcOpened, userID, &now
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "opened", Detail: strings.TrimSpace(fmt.Sprintf("%d offres reçues sur %d fournisseurs consultés. %s", len(quotes), len(r.Invitations), r.Derogation)), At: now})
}

// Award chooses a quote. noConflict is the declaration that the person has no interest in the chosen supplier.
func (s *Service) Award(ctx context.Context, userID, requestID, invitationID, justification string, noConflict bool) error {
	r, err := s.mine(ctx, userID, requestID, canBuy)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcOpened {
		return domain.ErrProcState
	}
	if !noConflict {
		return invalid("no_conflict", "declare that you have no interest in this supplier")
	}
	quotes, err := s.repo.Quotes(ctx, requestID)
	if err != nil {
		return err
	}
	var chosen *domain.ProcQuote
	for i := range quotes {
		if quotes[i].InvitationID == invitationID {
			chosen = &quotes[i]
		}
	}
	if chosen == nil {
		return invalid("quote", "choose one of the quotes received")
	}
	justification = clip(justification, 2000)
	if (invitationID != cheapest(quotes) || r.Derogation != "") && utf8.RuneCountInString(justification) < 15 {
		return invalid("justification", "write why: this is not the cheapest complete quote, or the minimum was not reached")
	}
	now := s.now()
	r.AwardedInvitation, r.Justification, r.AwardedBy, r.AwardedAt = invitationID, justification, userID, &now
	r.Status = domain.ProcAwarded
	// A derogation always takes a second person.
	if r.SecondApproval || r.Derogation != "" {
		r.Status = domain.ProcAwaitingApproval
	}
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "awarded", Detail: strings.TrimSpace(chosen.SupplierName + ". " + justification), At: now})
}

// Approve confirms an award, by someone else than who made it.
func (s *Service) Approve(ctx context.Context, userID, requestID string) error {
	r, err := s.mine(ctx, userID, requestID, canRule)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcAwaitingApproval {
		return domain.ErrProcState
	}
	if r.AwardedBy == userID {
		return invalid("approval", "another person must approve your choice")
	}
	now := s.now()
	r.Status, r.ApprovedBy, r.ApprovedAt = domain.ProcAwarded, userID, &now
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "approved", At: now})
}

// Return sends an award back to be done again.
func (s *Service) Return(ctx context.Context, userID, requestID, reason string) error {
	r, err := s.mine(ctx, userID, requestID, canRule)
	if err != nil {
		return err
	}
	if r.Status != domain.ProcAwaitingApproval {
		return domain.ErrProcState
	}
	if reason = clip(reason, 1000); reason == "" {
		return invalid("reason", "required")
	}
	r.Status, r.AwardedInvitation, r.Justification, r.AwardedBy, r.AwardedAt = domain.ProcOpened, "", "", "", nil
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "returned", Detail: reason, At: s.now()})
}

// Cancel abandons a consultation that was not awarded.
func (s *Service) Cancel(ctx context.Context, userID, requestID, reason string) error {
	r, err := s.mine(ctx, userID, requestID, canBuy)
	if err != nil {
		return err
	}
	if r.Status == domain.ProcAwarded || r.Status == domain.ProcCancelled {
		return domain.ErrProcState
	}
	if reason = clip(reason, 1000); reason == "" {
		return invalid("reason", "required")
	}
	r.Status, r.CancelReason = domain.ProcCancelled, reason
	return s.repo.Save(ctx, r, domain.ProcEvent{ActorID: userID, Kind: "cancelled", Detail: reason, At: s.now()})
}
