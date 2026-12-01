package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/application/negotiation"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeNegotiator struct {
	list    []negotiation.Snapshot
	started []negotiation.StartRequest
	did     []string
	err     error
}

func (f *fakeNegotiator) Start(_ context.Context, _ string, req negotiation.StartRequest) (*negotiation.Snapshot, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.started = append(f.started, req)
	return &negotiation.Snapshot{Negotiation: negotiation.Negotiation{ID: "n1", Title: "Téléphone", Quantity: req.Quantity, Currency: "USD",
		Deadline: time.Now().Add(48 * time.Hour)}, Participants: []negotiation.Participant{{ID: "p1"}}}, nil
}
func (f *fakeNegotiator) ListForBuyer(context.Context, string) ([]negotiation.Snapshot, error) {
	return f.list, nil
}
func (f *fakeNegotiator) Get(_ context.Context, _, id string) (*negotiation.Snapshot, error) {
	for i := range f.list {
		if f.list[i].Negotiation.ID == id {
			return &f.list[i], nil
		}
	}
	return nil, negotiation.ErrNotFound
}
func (f *fakeNegotiator) Accept(_ context.Context, _, id, offerID string) (*negotiation.Snapshot, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.did = append(f.did, "accept "+id+" "+offerID)
	s := f.list[0]
	s.Negotiation.OrderID = "order-77"
	return &s, nil
}
func (f *fakeNegotiator) Reject(_ context.Context, _, id, participant string) (*negotiation.Snapshot, error) {
	f.did = append(f.did, "reject "+id+" "+participant)
	return &f.list[0], f.err
}
func (f *fakeNegotiator) Counter(_ context.Context, _, id string, req negotiation.CounterRequest) (*negotiation.Snapshot, error) {
	f.did = append(f.did, "counter "+id+" "+req.ParticipantID+" "+formatPrice(req.UnitPrice, "USD"))
	return &f.list[0], f.err
}
func (f *fakeNegotiator) Cancel(_ context.Context, _, id string) (*negotiation.Snapshot, error) {
	f.did = append(f.did, "cancel "+id)
	return &f.list[0], f.err
}

type fakeListings map[string]*domain.Listing

func (f fakeListings) FindByID(_ context.Context, id string) (*domain.Listing, error) {
	if l, ok := f[id]; ok {
		return l, nil
	}
	return nil, errors.New("not found")
}

type haggleChat struct {
	t    *testing.T
	p    *ConversationProcessor
	cx   *domain.ConversationContext
	conv *domain.Conversation
}

func newHaggleChat(t *testing.T, negotiator *fakeNegotiator) *haggleChat {
	published := func(id, title string, price float64, metadata map[string]interface{}) *domain.Listing {
		return &domain.Listing{ID: id, Title: title, PriceAmount: price, PriceCurrency: "USD", Status: domain.ListingStatusPublished, Metadata: metadata}
	}
	p := NewConversationProcessor(ProcessorConfig{Payments: &fakeGateway{}, WebURL: "https://example.test"}).
		WithNegotiations(negotiator, fakeListings{"l1": published("l1", "Téléphone", 40, nil), "l2": published("l2", "Tablette", 90, nil),
			"demo": published("demo", "Modèle", 10, map[string]interface{}{"demo": true})})
	return &haggleChat{t: t, p: p, conv: &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp},
		cx: &domain.ConversationContext{Language: "fr", CurrentListing: &domain.ListingRef{ID: "l1", Title: "Téléphone"}}}
}

// say sends a message and returns the reply, or nil when the negotiation leaves the message to the rest of the chat.
func (h *haggleChat) say(text string) *domain.ConversationResponse {
	h.t.Helper()
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	result, handled := h.p.negotiationChat(ctx, h.conv, h.cx, &ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp,
		Actor: domain.NewCommerceActor("buyer-1", domain.ActorTypeCustomer)})
	if !handled {
		return nil
	}
	return result.Response
}

func (h *haggleChat) expect(text string, parts ...string) *domain.ConversationResponse {
	h.t.Helper()
	resp := h.say(text)
	if resp == nil {
		h.t.Fatalf("%q not handled", text)
	}
	for _, part := range parts {
		if !strings.Contains(resp.Text, part) {
			h.t.Errorf("%q: missing %q in %q", text, part, resp.Text)
		}
	}
	return resp
}

func TestNegotiationRequestIsSentOnlyAfterAYes(t *testing.T) {
	engine := &fakeNegotiator{}
	h := newHaggleChat(t, engine)
	h.expect("Négocier le prix", "Téléphone", "40,00 USD", "Combien d’unités")
	h.expect("2", "Quel prix par unité", "40,00 USD")
	h.expect("50", "au-dessus du prix affiché")
	h.expect("30 000 FC", "est en USD")
	h.expect("30 $", "Et le maximum", "ne le voit jamais")
	h.expect("25", "ne peut pas être inférieur")
	resp := h.expect("35", "Demander le meilleur prix", "2 × « Téléphone »", "30,00 USD", "35,00 USD", "jamais communiqué", "Rien n’est commandé")
	if resp.Confirmation == nil || resp.Confirmation.ActionID == "" || len(engine.started) != 0 {
		t.Fatalf("a yes is asked first: %+v, started %d", resp.Confirmation, len(engine.started))
	}
	sent := h.expect("oui", "C’est envoyé", "« Téléphone »")
	if len(engine.started) != 1 {
		t.Fatalf("started: %d", len(engine.started))
	}
	req := engine.started[0]
	if req.Quantity != 2 || req.TargetPrice != 30 || req.MaxPrice != 35 || len(req.ListingIDs) != 1 || req.ListingIDs[0] != "l1" || req.ConversationID != "c1" {
		t.Errorf("request: %+v", req)
	}
	if watch, ok := sent.Metadata[NegotiationWatchKey].(NegotiationWatch); !ok || watch.NegotiationID != "n1" || watch.UserID != "buyer-1" {
		t.Errorf("the channel is not asked to report: %+v", sent.Metadata)
	}
	if h.cx.Haggle != nil || h.say("oui") != nil || len(engine.started) != 1 {
		t.Error("a second yes sends nothing")
	}
}

func TestNegotiationKeepsAPriceSaidAndCanBeDropped(t *testing.T) {
	engine := &fakeNegotiator{}
	h := newHaggleChat(t, engine)
	h.cx.CurrentListing = nil
	h.cx.ResultItems = []domain.ResultItemRef{{ID: "l1", Title: "Téléphone", RefType: "listing"}, {ID: "l2", Title: "Tablette", RefType: "listing"}}
	h.expect("essaie de négocier à 30 dollars", "Quelle offre")
	h.expect("1", "Téléphone", "Combien d’unités")
	h.expect("1", "maximum", "30,00 USD") // the price said at first is the wished one
	h.expect("même prix", "Demander le meilleur prix", "30,00 USD")
	h.expect("non", "rien n’a été envoyé")
	if len(engine.started) != 0 || h.cx.Haggle != nil {
		t.Fatalf("dropped: %+v", engine.started)
	}
	h.expect("négocier", "Quelle offre")
	h.expect("toutes", "Téléphone", "Tablette")
	// Another request drops the question and is left to the rest of the chat.
	if h.say("je cherche un hôtel à Gombe") != nil || h.cx.Haggle != nil {
		t.Errorf("another request: %+v", h.cx.Haggle)
	}
	for _, text := range []string{"je cherche un téléphone", "achète-le", "mes commandes", "2", "oui", "accepter", "je cherche un livre sur la négociation"} {
		if h.say(text) != nil {
			t.Errorf("%q is not about a negotiation", text)
		}
	}
}

func TestNegotiationRefusesWhatCannotBeNegotiated(t *testing.T) {
	engine := &fakeNegotiator{}
	h := newHaggleChat(t, engine)
	h.cx.CurrentListing = &domain.ListingRef{ID: "demo"}
	h.expect("négocier", "démonstration", "Rien n’a été envoyé")
	h.cx.CurrentListing = nil
	h.expect("négocier", "cherchez l’offre")

	h.cx.CurrentListing = &domain.ListingRef{ID: "l1"}
	engine.err = negotiation.ErrOwnOffer
	h.expect("négocier", "Combien")
	h.expect("1", "Quel prix")
	h.expect("30", "maximum")
	h.expect("30", "Demander")
	h.expect("oui", "votre propre entreprise")
}

func openNegotiation() negotiation.Snapshot {
	days := 3
	return negotiation.Snapshot{
		Negotiation: negotiation.Negotiation{ID: "n1", Title: "Téléphone", Quantity: 2, Currency: "USD", Status: negotiation.StatusNegotiating},
		Mandate:     negotiation.Mandate{TargetUnitMinor: 3000, MaxUnitMinor: 3500, MaxRounds: 2},
		Participants: []negotiation.Participant{
			{ID: "p1", OrganizationID: "org-1", SupplierName: "Alpha", ListingTitle: "Téléphone", Status: negotiation.PResponded, Round: 1},
			{ID: "p2", SupplierName: "Beta", ListingTitle: "Téléphone", Status: negotiation.PInvited, Round: 1},
		},
		Offers: []negotiation.Offer{{ID: "o1", ParticipantID: "p1", Author: negotiation.AuthorSupplier, UnitMinor: 3200, Quantity: 2, DeliveryDays: &days, Status: negotiation.OfferOpen}},
	}
}

func TestNegotiationDecisionsNameTheOfferAndWaitForAYes(t *testing.T) {
	engine := &fakeNegotiator{list: []negotiation.Snapshot{openNegotiation()}}
	h := newHaggleChat(t, engine)
	h.cx.CurrentListing = nil
	board := h.expect("mes négociations", "Demande 1", "Offre 1 · Alpha : 32,00 USD l’unité, livraison 3 j", "Beta : pas encore de réponse", "accepter 1")
	if got, _ := board.Metadata["suggestions"].([]string); len(got) != 2 || got[0] != "Accepter 1" {
		t.Errorf("choices: %v", got)
	}

	h.expect("proposer 33 pour 1", "inférieur à son offre", "accepter 1")
	h.expect("proposer 31 pour 1", "Proposer 31,00 USD", "Alpha")
	if len(engine.did) != 0 {
		t.Fatalf("done before the yes: %v", engine.did)
	}
	h.expect("oui", "Contre-proposition envoyée")

	h.expect("refuser 1", "Refuser l’offre de Alpha")
	h.expect("non", "rien n’a été envoyé")
	h.expect("accepter 2", "Aucune offre ne porte ce numéro")
	h.expect("annuler la négociation", "Annuler la demande", "Téléphone")
	h.expect("oui", "Demande annulée")

	resp := h.expect("j'accepte l'offre 1", "Accepter l’offre de Alpha", "2 × « Téléphone »", "64,00 USD", "rien n’est débité")
	if resp.Confirmation == nil {
		t.Fatal("accepting asks for a yes")
	}
	done := h.expect("oui", "Offre acceptée", "Total : 64 USD", "mobile money")
	if h.cx.Checkout == nil || h.cx.Checkout.OrderID != "order-77" || h.cx.Checkout.OrganizationID != "org-1" || h.cx.Checkout.Step != stepOffer || done.Metadata[CheckoutKey] == nil {
		t.Errorf("payment offered for the new order: %+v", h.cx.Checkout)
	}
	want := []string{"counter n1 p1 31 USD", "cancel n1", "accept n1 o1"}
	if strings.Join(engine.did, "; ") != strings.Join(want, "; ") {
		t.Errorf("done: %v, want %v", engine.did, want)
	}
}

func TestNegotiationOfferThatChangedIsNotAccepted(t *testing.T) {
	engine := &fakeNegotiator{list: []negotiation.Snapshot{openNegotiation()}}
	h := newHaggleChat(t, engine)
	h.expect("mes négociations", "Offre 1")
	engine.list[0].Offers[0].Status = negotiation.OfferSuperseded
	h.expect("accepter 1", "n’est plus ouverte")
	engine.list[0] = openNegotiation()
	h.expect("accepter 1", "Accepter l’offre")
	engine.err = negotiation.ErrClosed
	h.expect("oui", "close", "Rien n’a été modifié")
	if h.cx.Checkout != nil || len(engine.did) != 0 {
		t.Errorf("nothing done: %v %+v", engine.did, h.cx.Checkout)
	}
}

func TestReadPrice(t *testing.T) {
	for text, want := range map[string]int64{"30": 3000, "30,5": 3050, "30.50 $": 3050, "à 28 dollars": 2800, "1 200 USD": 120000} {
		if got, wrong, ok := readPrice(text, "USD"); !ok || wrong || got != want {
			t.Errorf("%q: %d wrong=%v ok=%v, want %d", text, got, wrong, ok, want)
		}
	}
	for text, want := range map[string]int64{"42 000 FC": 4200000, "42.000": 4200000, "800": 80000} {
		if got, wrong, ok := readPrice(text, "CDF"); !ok || wrong || got != want {
			t.Errorf("%q: %d wrong=%v ok=%v, want %d", text, got, wrong, ok, want)
		}
	}
	for _, text := range []string{"entre 20 et 30", "pas cher", "0", "je cherche un iphone 13", ""} {
		if _, _, ok := readPrice(text, "USD"); ok {
			t.Errorf("%q is no price", text)
		}
	}
	if _, wrong, ok := readPrice("20 $", "CDF"); !ok || !wrong {
		t.Error("another currency is noticed")
	}
}
