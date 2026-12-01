package whatsapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/application/negotiation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

type negotiationSnapshots map[string]*negotiation.Snapshot

func (n negotiationSnapshots) Get(_ context.Context, _, id string) (*negotiation.Snapshot, error) {
	if s, ok := n[id]; ok {
		return s, nil
	}
	return nil, negotiation.ErrNotFound
}

type negotiationNotices struct {
	rows map[string]domain.NegotiationNotice
}

func (s negotiationNotices) Save(_ context.Context, n domain.NegotiationNotice) error {
	s.rows[n.NegotiationID] = n
	return nil
}
func (s negotiationNotices) MarkSeen(_ context.Context, id string, seen []string) error {
	n := s.rows[id]
	n.Seen = seen
	s.rows[id] = n
	return nil
}
func (s negotiationNotices) Delete(_ context.Context, id string) error {
	delete(s.rows, id)
	return nil
}
func (s negotiationNotices) DeleteForUser(_ context.Context, userID string) error {
	for id, n := range s.rows {
		if n.UserID == userID {
			delete(s.rows, id)
		}
	}
	return nil
}
func (s negotiationNotices) Pending(context.Context, time.Duration) ([]domain.NegotiationNotice, error) {
	var out []domain.NegotiationNotice
	for _, n := range s.rows {
		out = append(out, n)
	}
	return out, nil
}

type refusableSender struct {
	sent   []string
	refuse bool
}

func (s *refusableSender) SendOutbound(_ context.Context, to string, m []whatsappinfra.OutboundMessage) error {
	if s.refuse {
		return errors.New("outside the 24 hour window")
	}
	s.sent = append(s.sent, to+" "+m[0].Text)
	return nil
}

func TestTheBuyerIsToldOnceWhatSuppliersAnswer(t *testing.T) {
	snap := &negotiation.Snapshot{
		Negotiation:  negotiation.Negotiation{ID: "n1", Title: "Téléphone", Quantity: 2, Currency: "USD", Status: negotiation.StatusNegotiating},
		Mandate:      negotiation.Mandate{TargetUnitMinor: 3000, MaxUnitMinor: 3517},
		Participants: []negotiation.Participant{{ID: "p1", SupplierName: "Alpha", ListingTitle: "Téléphone", Status: negotiation.PInvited}},
	}
	snapshots := negotiationSnapshots{"n1": snap}
	notices := negotiationNotices{rows: map[string]domain.NegotiationNotice{
		"n1":   {NegotiationID: "n1", UserID: "u1", Phone: "+243810000001", Language: "fr"},
		"gone": {NegotiationID: "gone", UserID: "u1", Phone: "+243810000001"},
	}}
	sender := &refusableSender{}
	b := NewBridge(BridgeConfig{Sender: sender}).WithNegotiations(snapshots, notices)
	run := func(want int) {
		t.Helper()
		if n, err := b.NotifyNegotiations(context.Background()); err != nil || n != want {
			t.Fatalf("sent %d (%v), want %d: %v", n, err, want, sender.sent)
		}
	}

	run(0) // nothing answered yet; a negotiation that no longer exists is dropped
	if _, kept := notices.rows["gone"]; kept {
		t.Error("a missing negotiation is still followed")
	}

	snap.Offers = []negotiation.Offer{{ID: "o1", ParticipantID: "p1", Author: negotiation.AuthorSupplier, UnitMinor: 3200, Quantity: 2, Status: negotiation.OfferOpen}}
	snap.Participants[0].Status = negotiation.PResponded
	run(1)
	run(0) // told once
	got := sender.sent[0]
	for _, part := range []string{"+243810000001", "Alpha propose 32,00 USD", "2 × « Téléphone »", "mes négociations"} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in %q", part, got)
		}
	}
	if strings.Contains(got, "35,17") {
		t.Errorf("the ceiling is not repeated in a notice: %q", got)
	}

	// A refused send is tried again, then given up.
	snap.Offers[0].Status = negotiation.OfferSuperseded
	snap.Offers = append(snap.Offers, negotiation.Offer{ID: "o2", ParticipantID: "p1", Author: negotiation.AuthorSupplier, UnitMinor: 3100, Quantity: 2, Status: negotiation.OfferOpen})
	sender.refuse = true
	for i := 0; i < noticeTries; i++ {
		run(0)
	}
	sender.refuse = false
	run(0)

	snap.Negotiation.Status = negotiation.StatusExpired
	snap.Offers[1].Status = negotiation.OfferSuperseded
	run(1)
	if !strings.Contains(sender.sent[1], "a expiré") {
		t.Errorf("expiry: %q", sender.sent[1])
	}
	if len(notices.rows) != 0 {
		t.Errorf("a finished negotiation is no longer followed: %v", notices.rows)
	}
}

func TestStopEndsThePersonsNegotiationAlerts(t *testing.T) {
	notices := negotiationNotices{rows: map[string]domain.NegotiationNotice{
		"n1": {NegotiationID: "n1", UserID: "u1"}, "n2": {NegotiationID: "n2", UserID: "u2"}}}
	b := NewBridge(BridgeConfig{}).WithNegotiations(negotiationSnapshots{}, notices)
	response := domain.NewConversationResponse("C’est noté", "fr")
	response.Metadata[conversation.StopAlertsKey] = "u1"
	b.stopAlerts(context.Background(), response)
	if _, kept := notices.rows["n1"]; kept || len(notices.rows) != 1 {
		t.Errorf("rows: %v", notices.rows)
	}
	if _, left := response.Metadata[conversation.StopAlertsKey]; left {
		t.Error("the request stays in the reply")
	}
}
