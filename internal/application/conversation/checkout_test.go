package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeGateway struct {
	started  []domain.ChatPaymentOrder
	startErr error
	status   domain.PaymentStatus
}

func (g *fakeGateway) Start(_ context.Context, o domain.ChatPaymentOrder) (domain.ChatPayment, error) {
	g.started = append(g.started, o)
	if g.startErr != nil {
		return domain.ChatPayment{}, g.startErr
	}
	return domain.ChatPayment{ID: "pay-1", Status: domain.PaymentStatusPending}, nil
}

func (g *fakeGateway) Status(context.Context, string, string, string) (domain.ChatPayment, error) {
	return domain.ChatPayment{ID: "pay-1", Status: g.status}, nil
}

type fakeCustomers struct{}

func (fakeCustomers) FindByID(context.Context, string) (*domain.User, error) {
	return &domain.User{ID: "user-1", Phone: "+243810000000", DisplayName: "Trezutil user"}, nil
}

type checkoutChat struct {
	t       *testing.T
	p       *ConversationProcessor
	conv    *domain.Conversation
	cx      *domain.ConversationContext
	gateway *fakeGateway
}

func newCheckoutChat(t *testing.T) *checkoutChat {
	gateway := &fakeGateway{status: domain.PaymentStatusPending}
	return &checkoutChat{t: t, gateway: gateway,
		p: NewConversationProcessor(ProcessorConfig{Logger: zerolog.Nop(), ContextStore: &mockContextStore{},
			Payments: gateway, Customers: fakeCustomers{}, WebURL: "https://trezutil.com"}),
		conv: &domain.Conversation{ID: "conv-1", Channel: domain.ChannelWhatsApp},
		cx: &domain.ConversationContext{Language: "fr", Checkout: &domain.CheckoutState{
			Step: stepOffer, OrderID: "order-1", OrganizationID: "org-1", AmountMinor: 4000, Currency: "USD", UpdatedAt: time.Now().Unix()}},
	}
}

// say sends a message and returns the reply, "" when the checkout leaves it to
// the rest of the conversation.
func (c *checkoutChat) say(text string) string {
	result, handled := c.p.continueCheckout(context.Background(), c.conv, c.cx,
		&ProcessRequest{MessageText: text, Actor: domain.NewCommerceActor("user-1", domain.ActorTypeCustomer)})
	if !handled {
		return ""
	}
	return result.Response.Text
}

func (c *checkoutChat) expect(text, contains string) {
	c.t.Helper()
	if got := c.say(text); !strings.Contains(got, contains) {
		c.t.Fatalf("%q: got %q, want it to contain %q", text, got, contains)
	}
}

func (c *checkoutChat) toConfirmation() {
	c.expect("Payer maintenant", "mobile money")
	c.expect("M-Pesa", "+243810000000")
	c.expect("Ce numéro", "prénom")
	c.expect("Jean Mukendi", "e-mail")
	c.expect("jean@example.com", "Payer 40 USD avec M-Pesa")
}

func TestCheckout_PaysAnOrder(t *testing.T) {
	c := newCheckoutChat(t)
	c.toConfirmation()
	if len(c.gateway.started) != 0 {
		t.Fatal("nothing is charged before the confirmation")
	}
	c.expect("oui", "code PIN")
	want := domain.ChatPaymentOrder{UserID: "user-1", OrganizationID: "org-1", OrderID: "order-1",
		Amount: domain.NewMoney(4000, "USD"), Network: "vodacom_cd", Phone: "+243810000000",
		FirstName: "Jean", LastName: "Mukendi", Email: "jean@example.com", IdempotencyKey: "wa-order-1-0"}
	if len(c.gateway.started) != 1 || c.gateway.started[0] != want {
		t.Fatalf("started %+v, want %+v once", c.gateway.started, want)
	}
	// Asking again reads the payment; it never starts a second one.
	c.expect("payer", "attend encore")
	c.gateway.status = domain.PaymentStatusCaptured
	c.expect("Vérifier", "Paiement reçu")
	if c.cx.Checkout != nil || len(c.gateway.started) != 1 {
		t.Errorf("the checkout is over after one payment: %+v, %d started", c.cx.Checkout, len(c.gateway.started))
	}
}

func TestCheckout_RetryKeys(t *testing.T) {
	c := newCheckoutChat(t)
	c.toConfirmation()
	// Outcome unknown: the same attempt again, so nothing is charged twice.
	c.gateway.startErr = errors.New("timeout")
	c.expect("oui", "pas pu confirmer")
	c.gateway.startErr = nil
	c.expect("Réessayer", "mobile money")
	c.expect("Airtel Money", "+243810000000")
	c.expect("081 234 5678", "Payer 40 USD avec Airtel Money depuis le +243812345678")
	c.expect("oui", "code PIN")
	// Refused: a new attempt.
	c.gateway.status = domain.PaymentStatusFailed
	c.expect("vérifier", "n’a pas abouti")
	c.expect("Réessayer", "mobile money")
	c.expect("Orange Money", "débiter")
	c.expect("Ce numéro", "Payer 40 USD")
	c.expect("oui", "code PIN")
	// Refused again: "payer" goes straight to the next try.
	c.expect("payer", "Avec quel mobile money")
	var keys []string
	for _, o := range c.gateway.started {
		keys = append(keys, o.IdempotencyKey)
	}
	if got := strings.Join(keys, " "); got != "wa-order-1-0 wa-order-1-0 wa-order-1-1" {
		t.Errorf("idempotency keys: %s", got)
	}
}

func TestCheckout_StaysOutOfTheWay(t *testing.T) {
	c := newCheckoutChat(t)
	c.expect("payer", "mobile money")
	c.expect("1234", "jamais votre code PIN")
	if got := c.say("je cherche un hôtel à Gombe"); got != "" {
		t.Fatalf("a search is not part of the payment: %q", got)
	}
	// Set aside: a later yes belongs to something else, "payer" resumes.
	if got := c.say("oui"); got != "" {
		t.Fatalf("a bare yes must not resume a payment: %q", got)
	}
	c.expect("payer", "mobile money")
	c.expect("plus tard", "rien n’a été débité")
	if len(c.gateway.started) != 0 {
		t.Error("nothing was confirmed")
	}
	web := newCheckoutChat(t)
	web.conv.Channel = domain.ChannelWeb
	if got := web.say("payer"); got != "" {
		t.Errorf("the web pays in its own panel: %q", got)
	}
	// An old question expires: a name typed an hour later is not taken.
	old := newCheckoutChat(t)
	old.cx.Checkout.Step, old.cx.Checkout.UpdatedAt = stepConfirm, time.Now().Add(-time.Hour).Unix()
	if got := old.say("oui"); got != "" || len(old.gateway.started) != 0 {
		t.Errorf("an expired confirmation charges nothing: %q", got)
	}
}
