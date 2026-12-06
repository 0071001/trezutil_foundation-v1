package conversation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/application/negotiation"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeDesk struct {
	requests []negotiation.Snapshot
	did      []string
	offers   []negotiation.OfferRequest
	counter  int64 // a counter-offer coming back after an offer, when set
	err      error
}

func (f *fakeDesk) Inbox(context.Context, string) ([]negotiation.Snapshot, error) {
	return f.requests, nil
}
func (f *fakeDesk) SupplierGet(_ context.Context, _, id string) (*negotiation.Snapshot, error) {
	for i := range f.requests {
		if f.requests[i].Participants[0].ID == id {
			return &f.requests[i], nil
		}
	}
	return nil, negotiation.ErrNotFound
}
func (f *fakeDesk) SupplierOffer(ctx context.Context, user, id string, req negotiation.OfferRequest) (*negotiation.Snapshot, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.offers = append(f.offers, req)
	f.did = append(f.did, "offer "+id)
	s, err := f.SupplierGet(ctx, user, id)
	if err != nil || f.counter == 0 {
		return s, err
	}
	next := *s
	next.Offers = append(append([]negotiation.Offer{}, s.Offers...), negotiation.Offer{ID: "auto", ParticipantID: id, Author: negotiation.AuthorBuyer, UnitMinor: f.counter, Status: negotiation.OfferOpen})
	return &next, nil
}
func (f *fakeDesk) SupplierAcceptCounter(ctx context.Context, user, id string) (*negotiation.Snapshot, error) {
	f.did = append(f.did, "counter "+id)
	return f.SupplierGet(ctx, user, id)
}
func (f *fakeDesk) SupplierDecline(ctx context.Context, user, id, _ string) (*negotiation.Snapshot, error) {
	f.did = append(f.did, "decline "+id)
	return f.SupplierGet(ctx, user, id)
}

func priceRequest(id, title string, status negotiation.ParticipantStatus, counter int64) negotiation.Snapshot {
	s := negotiation.Snapshot{
		Negotiation:  negotiation.Negotiation{ID: "n-" + id, Quantity: 2, Currency: "USD", Status: negotiation.StatusSoliciting, Deadline: time.Now().Add(48 * time.Hour)},
		Participants: []negotiation.Participant{{ID: id, ListingTitle: title, ListUnitMinor: 4000, Status: status}},
	}
	if counter > 0 {
		s.Offers = []negotiation.Offer{{ID: "c-" + id, ParticipantID: id, Author: negotiation.AuthorBuyer, UnitMinor: counter, Status: negotiation.OfferOpen}}
	}
	return s
}

type supplierTalk struct {
	t  *testing.T
	p  *ConversationProcessor
	cx *domain.ConversationContext
}

func newSupplierTalk(t *testing.T, desk *fakeDesk) *supplierTalk {
	return &supplierTalk{t: t, p: NewConversationProcessor(ProcessorConfig{}).WithSupplierDesk(desk), cx: &domain.ConversationContext{Language: "fr"}}
}

func (s *supplierTalk) say(text string) *domain.ConversationResponse {
	s.t.Helper()
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	result, handled := s.p.supplierChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, s.cx,
		&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("seller-1", domain.ActorTypeCustomer)})
	if !handled {
		return nil
	}
	return result.Response
}

func (s *supplierTalk) expect(text string, parts ...string) *domain.ConversationResponse {
	s.t.Helper()
	resp := s.say(text)
	if resp == nil {
		s.t.Fatalf("%q not handled", text)
	}
	for _, part := range parts {
		if !strings.Contains(resp.Text, part) {
			s.t.Errorf("%q: missing %q in %q", text, part, resp.Text)
		}
	}
	return resp
}

func choicesOf(resp *domain.ConversationResponse) string {
	c, _ := resp.Metadata["suggestions"].([]string)
	return strings.Join(c, "|")
}

func TestSupplierAnswersARequestFromTheChat(t *testing.T) {
	desk := &fakeDesk{requests: []negotiation.Snapshot{
		priceRequest("p1", "Ciment", negotiation.PInvited, 0), priceRequest("p2", "Sable", negotiation.PCountered, 3100),
		priceRequest("p3", "Gravier", negotiation.PAccepted, 0)}, counter: 3200}
	s := newSupplierTalk(t, desk)

	board := s.expect("mes demandes", "Demande 1 : 2 × « Ciment » — affiché 40,00 USD", "Demande 2 : 2 × « Sable »", "contre-proposition : 31,00 USD", "« Gravier » : votre offre a été retenue")
	if got := choicesOf(board); got != "Répondre 1|Répondre 2" {
		t.Errorf("choices: %q", got)
	}
	detail := s.expect("Répondre 1", "Ciment", "Répondez avant le")
	if got := choicesOf(detail); got != "Faire une offre|Décliner" {
		t.Errorf("with no counter-offer: %q", got)
	}
	s.expect("Faire une offre", "Votre prix à l’unité, en USD")
	s.expect("30 000 FC", "en USD")
	s.expect("38", "Délai de livraison")
	resp := s.expect("3", "Envoyer cette offre", "2 × « Ciment » à 38,00 USD", "livraison sous 3 jour(s)", "vous engage pendant 7 jours")
	if resp.Confirmation == nil || len(desk.did) != 0 {
		t.Fatalf("nothing is sent before the yes: %v", desk.did)
	}
	after := s.expect("oui", "Offre envoyée", "32,00 USD")
	if len(desk.offers) != 1 || desk.offers[0].UnitPrice != 38 || desk.offers[0].DeliveryDays == nil || *desk.offers[0].DeliveryDays != 3 || desk.offers[0].ValidDays != 7 {
		t.Fatalf("offer: %+v", desk.offers)
	}
	if got := choicesOf(after); got != "Accepter ce prix|Faire une offre|Décliner" {
		t.Errorf("after an immediate counter-offer: %q", got)
	}
	if s.say("oui") != nil || len(desk.offers) != 1 {
		t.Error("a second yes sends nothing")
	}
}

func TestSupplierShortcutsCounterAndDecline(t *testing.T) {
	desk := &fakeDesk{requests: []negotiation.Snapshot{priceRequest("p1", "Ciment", negotiation.PInvited, 0), priceRequest("p2", "Sable", negotiation.PCountered, 3100)}}
	s := newSupplierTalk(t, desk)

	s.expect("offre 36 pour 1", "Délai de livraison")
	s.expect("passer", "36,00 USD l’unité.")
	s.expect("non", "rien n’a été envoyé")

	s.expect("répondre 2", "Sable")
	s.expect("Accepter ce prix", "31,00 USD", "L’acheteur décide")
	s.expect("oui", "Offre envoyée")
	s.expect("décliner 1", "Décliner la demande", "Ciment")
	s.expect("oui", "Demande déclinée")
	if got := strings.Join(desk.did, "; "); got != "counter p2; decline p1" {
		t.Errorf("done: %s", got)
	}
	if len(desk.offers) != 0 {
		t.Errorf("a refused offer was sent: %+v", desk.offers)
	}
}

func TestSupplierChatLeavesOtherMessagesAlone(t *testing.T) {
	desk := &fakeDesk{requests: []negotiation.Snapshot{priceRequest("p1", "Ciment", negotiation.PInvited, 0)}}
	s := newSupplierTalk(t, desk)
	for _, text := range []string{"je cherche un téléphone", "accepter 1", "proposer 28 pour 1", "mes commandes", "mes négociations", "décliner", "2", "oui", "bonjour"} {
		if s.say(text) != nil {
			t.Errorf("%q is not a supplier command", text)
		}
	}
	s.expect("mes demandes", "Ciment")
	s.expect("répondre 1", "Ciment")
	s.expect("Faire une offre", "Votre prix")
	if s.say("je cherche un hôtel à Gombe") != nil || s.cx.SupplierDesk != nil || len(desk.did) != 0 {
		t.Errorf("another request drops the answer being prepared: %+v", s.cx.SupplierDesk)
	}
	desk.requests = nil
	s.expect("mes demandes", "Aucune demande de prix")
	desk.requests = []negotiation.Snapshot{priceRequest("p1", "Ciment", negotiation.PInvited, 0)}
	s.expect("offre 36 pour 1", "Délai")
	s.expect("passer", "Envoyer")
	desk.err = negotiation.ErrClosed
	s.expect("oui", "close", "Rien n’a été envoyé")
	if s.p.hasPriceRequests(context.Background(), "") {
		t.Error("nobody has requests")
	}
}
