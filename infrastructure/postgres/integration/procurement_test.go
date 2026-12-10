package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application/procurement"
	"github.com/trezutil/trezutil/internal/domain"
)

// A company consults three suppliers, who answer sealed; the choice is justified and approved by a second person.
func TestProcurement(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	orgs := postgres.NewOrganizationRepository(f.db.DB)
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	svc := procurement.New(postgres.NewProcurementStore(f.db.DB), postgres.NewUserRepository(f.db.DB), orgs).
		WithClock(func() time.Time { return now })

	profile, err := svc.SaveProfile(ctx, hOwnerA, domain.ProcProfile{LegalName: "Chantiers du Fleuve SARL", RCCM: "CD/KIN/1", SecondApproval: true})
	if err != nil {
		t.Fatal(err)
	}
	org := profile.OrganizationID
	if org == "" || profile.MinQuotes != 3 || profile.MinResponseHours != 72 {
		t.Fatalf("profile: %+v", profile)
	}

	// The suppliers are the accounts holding these numbers.
	const phoneB, phoneG, phoneG2 = "+243810000102", "+243810000103", "+243810000104"
	draft := procurement.Draft{
		OrganizationID: org, Title: "Ciment pour le chantier", Currency: "usd", BudgetMinor: 500_000, Deadline: now.Add(96 * time.Hour),
		Lines: []domain.ProcLine{
			{Designation: "Ciment 50 kg", QuantityX100: 10_000, Unit: "sac"},
			{Designation: "Sable", QuantityX100: 250, Unit: "m3"},
		},
		Invitees: []procurement.Invitee{{Name: "Dépôt B", Phone: phoneB}, {Name: "Dépôt C", Phone: phoneG}, {Name: "Dépôt D", Phone: phoneG2}},
	}
	refused := func(what, field string, err error) {
		t.Helper()
		var v *procurement.ValidationError
		if !errors.As(err, &v) || v.Field != field {
			t.Fatalf("%s: want a refusal on %s, got %v", what, field, err)
		}
	}

	few := draft
	few.Invitees = draft.Invitees[:2]
	_, err = svc.Launch(ctx, hOwnerA, few)
	refused("two suppliers", "suppliers", err)
	own := draft
	own.Invitees = append([]procurement.Invitee{{Name: "Moi", Phone: "0810000100"}}, draft.Invitees[:2]...)
	_, err = svc.Launch(ctx, hOwnerA, own)
	refused("consulting oneself", "suppliers", err)
	short := draft
	short.Deadline = now.Add(2 * time.Hour)
	_, err = svc.Launch(ctx, hOwnerA, short)
	refused("short deadline", "deadline", err)
	if _, err := svc.Launch(ctx, hOwnerB, draft); !errors.Is(err, domain.ErrProcNotFound) {
		t.Fatalf("an outsider launched: %v", err)
	}

	r, err := svc.Launch(ctx, hOwnerA, draft)
	if err != nil {
		t.Fatal(err)
	}
	if r.Number != "DP-2026-0001" {
		t.Fatalf("number %s", r.Number)
	}
	invB, invG, invG2 := r.Invitations[0].ID, r.Invitations[1].ID, r.Invitations[2].ID

	// Each supplier sees only their own consultation, without the budget.
	seen, err := svc.Received(ctx, hOwnerB)
	if err != nil || len(seen) != 1 || seen[0].Invitation.ID != invB || !seen[0].Open || seen[0].Buyer != "Chantiers du Fleuve SARL" {
		t.Fatalf("received: %+v %v", seen, err)
	}
	if _, err := svc.Invitation(ctx, hGuest, invB); !errors.Is(err, domain.ErrProcNotFound) {
		t.Fatalf("another number read the invitation: %v", err)
	}
	if _, err := svc.Invitation(ctx, hOwnerA, invB); !errors.Is(err, domain.ErrProcNotFound) {
		t.Fatalf("the buyer read the supplier side: %v", err)
	}

	quote := func(user, invitation string, cement, sand int64) *domain.ProcQuote {
		t.Helper()
		lines := []domain.ProcQuoteLine{{LineID: r.Lines[0].ID, UnitMinor: cement, Supplied: true}}
		if sand > 0 {
			lines = append(lines, domain.ProcQuoteLine{LineID: r.Lines[1].ID, UnitMinor: sand, Supplied: true})
		}
		q, err := svc.Submit(ctx, user, invitation, domain.ProcQuote{SupplierName: "Fournisseur " + user[len(user)-2:], Lines: lines, VATBps: 1600, ValidityDays: 30, TotalMinor: 1})
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	first := quote(hOwnerB, invB, 1_200, 4_000)
	// 100 bags at 12.00 and 2,5 m3 at 40.00, plus 16 %: computed here, not taken from the supplier.
	if first.SubtotalMinor != 130_000 || first.TotalMinor != 150_800 || !first.Complete {
		t.Fatalf("totals: %+v", first)
	}
	if again := quote(hOwnerB, invB, 1_100, 4_000); again.Revision != 2 {
		t.Fatalf("revision %d", again.Revision)
	}

	// Sealed: the buyer knows who answered, never the amounts.
	view, err := svc.Get(ctx, hOwnerA, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range view.Responses {
		if res.Quote != nil {
			t.Fatalf("a quote is visible before the opening: %+v", res)
		}
	}
	if !view.Responses[0].Answered || view.Cheapest != "" {
		t.Fatalf("sealed view: %+v", view)
	}
	refused("opening early", "deadline", svc.Open(ctx, hOwnerA, r.ID, "nous sommes pressés"))

	// Only one line priced: incomplete, so never counted as the cheapest.
	if partial := quote(hGuest, invG, 500, 0); partial.Complete {
		t.Fatal("a partial quote counted as complete")
	}

	now = r.Deadline.Add(time.Minute)
	if _, err := svc.Submit(ctx, hGuest2, invG2, domain.ProcQuote{SupplierName: "Tard", ValidityDays: 30,
		Lines: []domain.ProcQuoteLine{{LineID: r.Lines[0].ID, UnitMinor: 1, Supplied: true}}}); !errors.Is(err, domain.ErrProcState) {
		t.Fatalf("a late quote: %v", err)
	}
	refused("under the minimum", "derogation", svc.Open(ctx, hOwnerA, r.ID, ""))

	// The buyer waits for the third quote instead.
	if err := svc.Extend(ctx, hOwnerA, r.ID, now.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	quote(hGuest2, invG2, 1_300, 4_500)
	now = now.Add(49 * time.Hour)
	if err := svc.Open(ctx, hOwnerA, r.ID, ""); err != nil {
		t.Fatal(err)
	}
	view, err = svc.Get(ctx, hOwnerA, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Cheapest != invB || view.Responses[1].Quote == nil {
		t.Fatalf("opened view: cheapest %s %+v", view.Cheapest, view.Responses)
	}

	refused("without the declaration", "no_conflict", svc.Award(ctx, hOwnerA, r.ID, invG2, "meilleur délai de livraison", false))
	refused("dearer without reason", "justification", svc.Award(ctx, hOwnerA, r.ID, invG2, "", true))
	if err := svc.Award(ctx, hOwnerA, r.ID, invG2, "Seul à livrer avant la reprise du chantier", true); err != nil {
		t.Fatal(err)
	}
	refused("approving one's own choice", "approval", svc.Approve(ctx, hOwnerA, r.ID))

	// A buyer can choose but not approve; an administrator approves.
	if err := orgs.AddMember(ctx, domain.NewOrganizationMember(hStaffA, org, domain.OrganizationRoleOperations)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Approve(ctx, hStaffA, r.ID); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("a buyer approved: %v", err)
	}
	exec(t, f.db, `UPDATE organization_members SET membership_role = 'admin' WHERE organization_id = $1 AND user_id = $2`, org, hStaffA)
	if err := svc.Approve(ctx, hStaffA, r.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, hOwnerA, r.ID, "changement d'avis"); !errors.Is(err, domain.ErrProcState) {
		t.Fatalf("an awarded request was cancelled: %v", err)
	}
	if won, err := svc.Invitation(ctx, hGuest2, invG2); err != nil || won.Result != "selected" || won.Open {
		t.Fatalf("winner: %+v %v", won, err)
	}
	if lost, err := svc.Invitation(ctx, hOwnerB, invB); err != nil || lost.Result != "not_selected" {
		t.Fatalf("other: %+v %v", lost, err)
	}

	// The journal and the quotes cannot be rewritten.
	for _, q := range []string{`UPDATE procurement_events SET detail = 'x'`, `UPDATE procurement_quotes SET total_minor = 1`, `DELETE FROM procurement_quotes`} {
		if _, err := f.db.DB.ExecContext(ctx, q); err == nil {
			t.Fatalf("accepted: %s", q)
		}
	}
	if view, err = svc.Get(ctx, hStaffA, r.ID); err != nil || len(view.Events) < 8 || view.Request.Status != domain.ProcAwarded {
		t.Fatalf("journal: %+v %v", view, err)
	}

	// The second consultation takes the next number.
	next := draft
	next.Deadline = now.Add(96 * time.Hour)
	r2, err := svc.Launch(ctx, hOwnerA, next)
	if err != nil {
		t.Fatalf("second: %+v %v", r2, err)
	}
	if list, err := svc.List(ctx, hOwnerA, org); err != nil || len(list) != 2 || list[1].Invited != 3 || list[1].Answered != 3 || list[0].Answered != 0 {
		t.Fatalf("list counts: %+v %v", list, err)
	}
	if r2.Number != "DP-2026-0002" {
		t.Fatalf("number %s", r2.Number)
	}
}
