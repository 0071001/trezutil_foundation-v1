package domain

import (
	"context"
	"errors"
	"time"
)

// Company procurement: a request for pro forma quotes sent to several suppliers, sealed until it is opened.

const (
	ProcConsulting       = "consulting" // quotes are being received
	ProcOpened           = "opened"     // quotes are revealed, nobody may submit
	ProcAwaitingApproval = "awaiting_approval"
	ProcAwarded          = "awarded"
	ProcCancelled        = "cancelled"
)

var (
	ErrProcNotFound = errors.New("not found")
	ErrProcInvalid  = errors.New("invalid")
	ErrProcState    = errors.New("not possible at this stage")
	ErrProcChanged  = errors.New("changed by someone else, reload")
)

// ProcProfile is a company that buys, with its own rules.
type ProcProfile struct {
	OrganizationID   string
	LegalName        string
	RCCM             string
	IDNat            string
	NIF              string
	Address          string
	MinQuotes        int
	MinResponseHours int
	SecondApproval   bool
}

// ProcLine is one thing asked for. Quantity is in hundredths (250 is 2,5).
type ProcLine struct {
	ID           string
	Position     int
	Designation  string
	QuantityX100 int64
	Unit         string
	Specs        string
}

// ProcInvitation is a supplier consulted, identified by phone number.
type ProcInvitation struct {
	ID            string
	RequestID     string
	Name          string
	Phone         string
	DeclinedAt    *time.Time
	DeclineReason string
	InvitedAt     time.Time
}

// ProcQuoteLine answers one line: a unit price, or "not supplied".
type ProcQuoteLine struct {
	LineID    string `json:"line_id"`
	UnitMinor int64  `json:"unit_minor"`
	Supplied  bool   `json:"supplied"`
	Note      string `json:"note,omitempty"`
}

// ProcQuote is one revision of a supplier's pro forma.
type ProcQuote struct {
	InvitationID  string
	Revision      int
	SubmittedBy   string
	SupplierName  string
	RCCM          string
	IDNat         string
	NIF           string
	Lines         []ProcQuoteLine
	VATBps        int
	DeliveryDays  int
	ValidityDays  int
	PaymentTerms  string
	Note          string
	SubtotalMinor int64
	VATMinor      int64
	TotalMinor    int64
	Complete      bool
	SubmittedAt   time.Time
}

// ProcEvent is one entry of a request's journal.
type ProcEvent struct {
	ActorID string
	Kind    string
	Detail  string
	At      time.Time
}

// ProcRequest is a consultation.
type ProcRequest struct {
	ID                string
	OrganizationID    string
	Number            string
	Title             string
	Status            string
	Currency          string
	DeliveryPlace     string
	DeliveryDate      string // YYYY-MM-DD or empty
	BudgetMinor       int64  // 0 when none; never shown to a supplier
	Conditions        string
	MinQuotes         int
	SecondApproval    bool
	Deadline          time.Time
	CreatedBy         string
	OpenedBy          string
	OpenedAt          *time.Time
	Derogation        string
	AwardedInvitation string
	Justification     string
	AwardedBy         string
	AwardedAt         *time.Time
	ApprovedBy        string
	ApprovedAt        *time.Time
	CancelReason      string
	Version           int
	CreatedAt         time.Time
	Lines             []ProcLine
	Invitations       []ProcInvitation
	// Filled by List only: how many suppliers were consulted and how many answered. Never any amount.
	Invited  int
	Answered int
}

// ProcurementRepository keeps procurement.
type ProcurementRepository interface {
	Profile(ctx context.Context, organizationID string) (*ProcProfile, error)
	SaveProfile(ctx context.Context, p *ProcProfile) error
	// CreateCompany registers a new organization of the owner with its buying profile.
	CreateCompany(ctx context.Context, ownerID, phone string, p *ProcProfile) error
	// Create numbers the request and writes it with its lines, invitations and first event.
	Create(ctx context.Context, r *ProcRequest, ev ProcEvent) error
	Get(ctx context.Context, id string) (*ProcRequest, error)
	List(ctx context.Context, organizationID string) ([]ProcRequest, error)
	// Save writes the changed fields and the event, if the version is still r.Version.
	Save(ctx context.Context, r *ProcRequest, ev ProcEvent) error
	AddInvitation(ctx context.Context, inv *ProcInvitation, ev ProcEvent) error
	Invitation(ctx context.Context, id string) (*ProcInvitation, error)
	InvitationsByPhone(ctx context.Context, phone string) ([]ProcInvitation, error)
	Decline(ctx context.Context, invitationID, reason string, ev ProcEvent, requestID string) error
	// AddQuote appends a revision, refused when the request no longer receives quotes at that time.
	AddQuote(ctx context.Context, requestID string, q *ProcQuote, now time.Time, ev ProcEvent) error
	// Quotes are the latest revision of each invitation of a request.
	Quotes(ctx context.Context, requestID string) ([]ProcQuote, error)
	Events(ctx context.Context, requestID string) ([]ProcEvent, error)
}
