package conversation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestServiceTopics(t *testing.T) {
	cases := map[serviceTopic][]string{
		topicPaymentClaim: {"j'ai payé", "J’ai déjà payé la commande", "mon paiement a échoué", "mon argent a été débité", "I have paid", "payment failed"},
		topicPayOrder:     {"payer ma commande", "je veux régler ma dernière commande", "combien je dois payer ?", "combien est-ce que je dois payer", "pay my order"},
		topicOrderProblem: {"je n'ai pas reçu ma commande", "il y a un problème avec ma commande", "I never received my parcel"},
		topicRefund:       {"je veux un remboursement", "remboursez-moi", "I want a refund"},
		topicReservations: {"mes réservations", "où en est ma réservation ?", "statut de ma réservation"},
		topicHuman:        {"je veux parler à un conseiller", "puis-je parler à quelqu'un ?", "contacter le service client", "service client", "I want to talk to a human"},
		topicData:         {"supprimer mes données", "effacez mon compte", "delete my account"},
		topicNegotiate:    {"essaie de négocier à 30 dollars", "Aide-moi à négocier un meilleur prix", "on peut marchander ?", "can you negotiate?"},
		topicStop:         {"stop", "STOP", "arrêtez", "désabonner", "unsubscribe"},
		topicPrice:        {"combien ?", "combien ça coûte ?", "c'est combien", "quel est le prix ?", "prix", "how much is it?"},
		topicThanks:       {"merci", "Merci beaucoup !", "ok merci", "thank you"},
		topicGoodbye:      {"au revoir", "bonne journée !", "bye"},
		topicNone: {"je cherche un téléphone", "achète-le", "je voudrais acheter quelque chose", "payer", "oui", "1",
			"contacter un agent immobilier", "je veux parler à un fournisseur", "annuler ma réservation", "je veux réserver une chambre",
			"merci, je cherche un hôtel", "je cherche un hôtel remboursable", "mes commandes", "Jardinage — 25 USD", "bonjour", "je cherche une maison à prix négociable", "un négociant en vin", "je veux un hôtel remboursable", "billet non remboursable", "combien de nuits", "stop au gaspillage", "le prix est trop élevé"},
	}
	for want, texts := range cases {
		for _, text := range texts {
			if got := serviceTopicOf(text); got != want {
				t.Errorf("%q: topic %d, want %d", text, got, want)
			}
		}
	}
}

func TestAnIdentifierIsOnlyAnsweredBySomethingThatPointsAtOne(t *testing.T) {
	for _, text := range []string{"2", "ORD-123", "630371c2-4dcc-475d-ac74-5bd6c3378165", "le deuxième", "celui-là", "this one"} {
		if !answersMissingParam("reservation_id", text) {
			t.Errorf("%q designates something", text)
		}
	}
	for _, text := range []string{"je veux vendre un téléphone", "supprimer mes données", "aidez-moi", "merci"} {
		if answersMissingParam("reservation_id", text) {
			t.Errorf("%q is no identifier", text)
		}
	}
}

type fakeCustomerBookings struct{ bookings []*domain.Reservation }

func (f fakeCustomerBookings) FindByCustomerID(context.Context, string, int, int) ([]*domain.Reservation, error) {
	return f.bookings, nil
}

func TestServiceRepliesStateWhatIsRecorded(t *testing.T) {
	order := &domain.Order{ID: "630371c2-4dcc-475d-ac74-5bd6c3378165", OrganizationID: "org-1", Status: domain.OrderStatusPendingPayment,
		TotalAmount: domain.Money{AmountMinor: 4000, Currency: "USD"}, Items: []*domain.OrderItem{{Title: "Nettoyage de maison", Quantity: 1}}}
	paid := &domain.Order{ID: "99999999-0000", Status: domain.OrderStatusPaid, TotalAmount: domain.Money{AmountMinor: 80000, Currency: "CDF"}}
	store := &fakeCustomerOrders{orders: []*domain.Order{paid, order}}
	start := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC).Unix()
	config := ProcessorConfig{Orders: store, WebURL: "https://example.test", Payments: &fakeGateway{},
		Reservations: fakeCustomerBookings{[]*domain.Reservation{{ID: "abcdef12-3456", Status: domain.ReservationStatusConfirmed, StartAt: start,
			PricingSnapshot: &domain.PricingSnapshot{TotalAmount: domain.Money{AmountMinor: 12000, Currency: "USD"}}}}}}
	p := NewConversationProcessor(config)
	conv := &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}
	buyer := domain.NewCommerceActor("buyer-1", domain.ActorTypeCustomer)
	whatsapp := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	ask := func(cx *domain.ConversationContext, actor domain.CommerceActor, text string) *domain.ConversationResponse {
		t.Helper()
		result, handled := p.serviceReply(whatsapp, conv, cx, &ProcessRequest{MessageText: text, Actor: actor, Channel: domain.ChannelWhatsApp})
		if !handled {
			t.Fatalf("%q not answered", text)
		}
		return result.Response
	}
	has := func(resp *domain.ConversationResponse, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(resp.Text, part) {
				t.Errorf("missing %q in %q", part, resp.Text)
			}
		}
	}
	french := func() *domain.ConversationContext { return &domain.ConversationContext{Language: "fr"} }

	// A claim changes nothing and shows the record.
	cx := french()
	resp := ask(cx, buyer, "j'ai payé")
	has(resp, "un message ne suffit pas", "en attente de paiement", "payée, en attente du vendeur", "ne payez pas une deuxième fois", "ne peux pas encore transférer")
	if cx.Checkout != nil {
		t.Errorf("a claim starts no payment: %+v", cx.Checkout)
	}

	// Paying picks the latest order still to be paid and offers mobile money.
	cx = french()
	resp = ask(cx, buyer, "payer ma commande")
	has(resp, "Commande à payer", "630371c2", "Payer maintenant par mobile money")
	if cx.Checkout == nil || cx.Checkout.OrderID != order.ID || cx.Checkout.OrganizationID != "org-1" || cx.Checkout.Step != stepOffer {
		t.Fatalf("checkout: %+v", cx.Checkout)
	}
	// A payment already on the payer's phone is not replaced.
	cx = french()
	cx.Checkout = &domain.CheckoutState{Step: stepWaiting, OrderID: "other", PaymentID: "p1"}
	has(ask(cx, buyer, "payer ma commande"), "https://example.test/purchases/"+order.ID)
	if cx.Checkout.OrderID != "other" || cx.Checkout.Step != stepWaiting {
		t.Errorf("waiting payment replaced: %+v", cx.Checkout)
	}

	has(ask(french(), buyer, "je veux un remboursement"), "ne peut pas être fait depuis cette conversation", "rien n’a été modifié", "630371c2")
	has(ask(french(), buyer, "mes réservations"), "12/12/2026 14:00", "120 USD", "confirmée", "réf. abcdef12")
	has(ask(french(), buyer, "supprimer mes données"), "Rien n’a été supprimé", "https://example.test/settings")
	has(ask(french(), domain.NewCommerceActor("guest:c1", domain.ActorTypeGuest), "j'ai payé"), "Connectez-vous")
	has(ask(french(), buyer, "merci"), "Avec plaisir")
	p.listings = fakeListings{"l1": {ID: "l1", Title: "Téléphone", PriceAmount: 40, PriceCurrency: "USD", Status: domain.ListingStatusPublished}}
	looking := french()
	looking.CurrentListing = &domain.ListingRef{ID: "l1"}
	has(ask(looking, buyer, "combien ça coûte ?"), "Téléphone — 40 USD", "achète-le")
	if _, handled := p.serviceReply(whatsapp, conv, french(), &ProcessRequest{MessageText: "combien ?", Actor: buyer}); handled {
		t.Error("with no offer in sight the price question is left to the normal flow")
	}
	stopped := ask(french(), buyer, "stop")
	has(stopped, "plus d’alertes de négociation", "paiement que vous lancez")
	if stopped.Metadata[StopAlertsKey] != buyer.ID {
		t.Errorf("the channel is not asked to stop: %+v", stopped.Metadata)
	}

	// The short reference shown in a list names the record; the question "which one?" shows them.
	if got := p.fullReference(whatsapp, "fr", buyer.ID, "reservation_id", "abcdef12"); got != "abcdef12-3456" {
		t.Errorf("short reference: %q", got)
	}
	for _, value := range []string{"deadbeef", "abc", "le deuxième"} {
		if got := p.fullReference(whatsapp, "fr", buyer.ID, "reservation_id", value); got != value {
			t.Errorf("%q: %q", value, got)
		}
	}
	question := domain.NewConversationResponse("De quelle commande parlez-vous ?", "fr")
	p.showReferences(whatsapp, question, []domain.MissingParameter{{Name: "order_id"}}, buyer)
	has(question, "De quelle commande", "630371c2", "99999999")

	toCancel := &domain.CommerceAction{ActionType: domain.ActionCancelOrder, Parameters: map[string]interface{}{"order_id": order.ID}}
	if got := p.cancelSummary(whatsapp, "fr", buyer.ID, toCancel); !strings.Contains(got, "À annuler") || !strings.Contains(got, "630371c2") {
		t.Errorf("cancel summary: %q", got)
	}
	toCancel.Parameters["order_id"] = "someone-elses"
	if got := p.cancelSummary(whatsapp, "fr", buyer.ID, toCancel); got != "" {
		t.Errorf("a record that is not theirs is not described: %q", got)
	}

	p.supportContact = "aide@example.test"
	has(ask(french(), buyer, "je veux parler à un conseiller"), "aide@example.test")

	store.orders = []*domain.Order{paid}
	has(ask(french(), buyer, "payer ma commande"), "aucune commande en attente de paiement")
	store.orders = nil
	has(ask(french(), buyer, "payer ma commande"), "pas encore de commande")
}
