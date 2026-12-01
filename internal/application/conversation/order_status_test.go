package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestAsksOrderStatus(t *testing.T) {
	for _, text := range []string{
		"où en est ma commande ?", "Ou en est ma commande", "suivre ma commande", "suivi de ma commande",
		"mes commandes", "Mes achats ?", "Montre mes commandes", "quel est le statut de ma dernière commande",
		"je veux voir mes commandes", "quand arrive mon colis ?", "ma commande est-elle livrée ?",
		"where is my order?", "track my order", "Show my orders", "my orders",
	} {
		if !asksOrderStatus(text) {
			t.Errorf("not read as a question about orders: %q", text)
		}
	}
	for _, text := range []string{
		"annuler ma commande", "je veux annuler mes commandes", "je veux passer ma commande", "je voudrais commander un téléphone",
		"achète-le", "je cherche un téléphone", "où est le restaurant ?", "voir les téléphones", "cancel my order",
		"je veux changer ma commande", "mon budget est de 30 dollars", "oui",
	} {
		if asksOrderStatus(text) {
			t.Errorf("wrongly read as a question about orders: %q", text)
		}
	}
}

func TestCancelAnOrderIsNotCancellingAReservation(t *testing.T) {
	for text, want := range map[string]domain.CommerceActionType{
		"annuler ma commande":    domain.ActionCancelOrder,
		"cancel my order":        domain.ActionCancelOrder,
		"annuler ma réservation": domain.ActionCancelReservation,
		"réserve-le":             domain.ActionCreateReservation,
		"annuler":                domain.ActionCancelReservation,
	} {
		if got := resolveActionTypeKeyword(text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

type fakeCustomerOrders struct {
	orders []*domain.Order
	err    error
	asked  string
}

func (f *fakeCustomerOrders) FindByCustomerID(_ context.Context, customerID string, _, _ int) ([]*domain.Order, error) {
	f.asked = customerID
	return f.orders, f.err
}

func TestOrderStatusAnswersFromTheStoredOrders(t *testing.T) {
	order := &domain.Order{ID: "630371c2-4dcc-475d-ac74-5bd6c3378165", Status: domain.OrderStatusPendingPayment,
		TotalAmount: domain.Money{AmountMinor: 4000, Currency: "USD"},
		Items:       []*domain.OrderItem{{Title: "Nettoyage de maison", Quantity: 2}}}
	store := &fakeCustomerOrders{orders: []*domain.Order{order}}
	p := NewConversationProcessor(ProcessorConfig{Orders: store, WebURL: "https://example.test/"})
	conv := &domain.Conversation{ID: "c1"}
	ask := func(cx *domain.ConversationContext, actor domain.CommerceActor, text string) (string, bool) {
		result, handled := p.orderStatus(context.Background(), conv, cx, &ProcessRequest{MessageText: text, Actor: actor})
		if !handled {
			return "", false
		}
		return result.Response.Text, true
	}
	buyer := domain.NewCommerceActor("buyer-1", domain.ActorTypeCustomer)

	waiting := &domain.ConversationContext{Language: "fr", MissingParameters: []domain.MissingParameter{{Name: "quantity"}},
		PendingAction: &domain.CommerceAction{}, Checkout: &domain.CheckoutState{Step: stepLater}}
	text, handled := ask(waiting, buyer, "où en est ma commande ?")
	if !handled || store.asked != "buyer-1" {
		t.Fatalf("handled=%v asked=%q", handled, store.asked)
	}
	for _, part := range []string{"2 × Nettoyage de maison", "40 USD", "en attente de paiement", "réf. 630371c2", "https://example.test/purchases"} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in %q", part, text)
		}
	}
	if waiting.HasMissingParameters() || waiting.PendingAction != nil || waiting.Checkout == nil {
		t.Errorf("the waiting question is dropped and the payment kept: %+v", waiting)
	}

	if text, _ := ask(&domain.ConversationContext{Language: "fr"}, domain.NewCommerceActor("guest:c1", domain.ActorTypeGuest), "mes commandes"); !strings.Contains(text, "Connectez-vous") {
		t.Errorf("guest: %q", text)
	}
	store.orders = nil
	if text, _ := ask(&domain.ConversationContext{Language: "fr"}, buyer, "mes commandes"); !strings.Contains(text, "pas encore de commande") {
		t.Errorf("no order: %q", text)
	}
	store.err = errors.New("database away")
	if text, _ := ask(&domain.ConversationContext{Language: "fr"}, buyer, "mes commandes"); !strings.Contains(text, "Rien n’a été modifié") {
		t.Errorf("unreadable: %q", text)
	}
	if _, handled := ask(&domain.ConversationContext{}, buyer, "je cherche un téléphone"); handled {
		t.Error("another request is left to the normal flow")
	}
}
