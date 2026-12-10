package conversation

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

type fakeSales struct {
	order domain.SellerOrder
	calls []string
}

func (f *fakeSales) Mine(_ context.Context, actor string) ([]domain.SellerOrder, error) {
	if actor != "seller" {
		return nil, nil
	}
	return []domain.SellerOrder{f.order}, nil
}
func (f *fakeSales) Find(_ context.Context, actor, ref string) (*domain.SellerOrder, error) {
	if actor != "seller" || ref != "ABC123" {
		return nil, domain.ErrSellerOrderNotFound
	}
	o := f.order
	return &o, nil
}
func (f *fakeSales) step(call string, to domain.SellerOrderStatus) (*domain.SellerOrder, error) {
	f.calls = append(f.calls, call)
	f.order.Status = to
	o := f.order
	return &o, nil
}
func (f *fakeSales) Accept(_ context.Context, _, _, when string) (*domain.SellerOrder, error) {
	return f.step("accept:"+when, domain.SellerOrderAccepted)
}
func (f *fakeSales) Ready(context.Context, string, string) (*domain.SellerOrder, error) {
	return f.step("ready", domain.SellerOrderReady)
}
func (f *fakeSales) Handover(_ context.Context, _, _, code string) (*domain.SellerOrder, error) {
	if code != "4321" {
		o := f.order
		return &o, domain.ErrWrongProofCode
	}
	return f.step("handover", domain.SellerOrderDone)
}
func (f *fakeSales) Refuse(_ context.Context, _, _, reason string) (*domain.SellerOrder, error) {
	return f.step("refuse:"+reason, domain.SellerOrderRefused)
}

func sellerTalk(sales *fakeSales, actor string) func(string) *domain.ConversationResponse {
	p := NewConversationProcessor(ProcessorConfig{}).WithSellerOrders(sales)
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	return func(text string) *domain.ConversationResponse {
		r, handled := p.sellerOrderChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx,
			&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor(actor, domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return r.Response
	}
}

func newSales() *fakeSales {
	return &fakeSales{order: domain.SellerOrder{OrderID: "abc12300-0000", Status: domain.SellerOrderNew, Summary: "2 × Sac de riz", GoodsMinor: 6000, Currency: "USD"}}
}

func choices(r *domain.ConversationResponse) string {
	list, _ := r.Metadata["suggestions"].([]string)
	return strings.Join(list, "|")
}

func TestTheSellerAnswersAnOrderFromWhatsApp(t *testing.T) {
	sales := newSales()
	say := sellerTalk(sales, "seller")
	must(t, say("commandes reçues"), "ABC123", "Sac de riz")
	must(t, say("détails abc123"), "60 USD", "à retirer chez vous")

	r := say("accepter ABC123")
	must(t, r, "acceptée", "Quand")
	if choices(r) != "Aujourd’hui|Demain|Dans 2-3 jours" {
		t.Fatalf("choices: %s", choices(r))
	}
	r = say("Demain")
	must(t, r, "prête demain", "prévenu")
	if choices(r) != "prête ABC123|détails ABC123" {
		t.Fatalf("choices: %s", choices(r))
	}
	must(t, say("prête ABC123"), "remise ABC123 1234")
	must(t, say("remise ABC123 0000"), "Ne la remettez pas")
	must(t, say("remise ABC123 4321"), "remise ✅")
	want := "accept:|accept:demain|ready|handover"
	if got := strings.Join(sales.calls, "|"); got != want {
		t.Fatalf("calls: %s", got)
	}
}

func TestRefusingAnOrderAsksForTheReasonFirst(t *testing.T) {
	for answer, want := range map[string]string{"Rupture de stock": "refuse:article en rupture de stock", "2": "refuse:le prix a changé", "Non, je garde": ""} {
		sales := newSales()
		say := sellerTalk(sales, "seller")
		r := say("rupture ABC123")
		must(t, r, "pourquoi", "rembourse")
		if len(sales.calls) != 0 {
			t.Fatalf("refunded on the first tap: %v", sales.calls)
		}
		say(answer)
		if got := strings.Join(sales.calls, "|"); got != want {
			t.Fatalf("%q: %s", answer, got)
		}
	}
	sales := newSales()
	say := sellerTalk(sales, "seller")
	must(t, say("refuser ABC123 article abîmé"), "annulée")
	if sales.calls[0] != "refuse:article abîmé" {
		t.Fatalf("calls: %v", sales.calls)
	}
}

func TestOtherMessagesPassThrough(t *testing.T) {
	sales := newSales()
	say := sellerTalk(sales, "seller")
	say("accepter ABC123")
	if say("je cherche un frigo") != nil || say("Demain") != nil {
		t.Fatal("a new subject, and a late answer, must not be taken")
	}
	// A reference that is not theirs is left to the restaurant's commands; "rupture" is only ours.
	other := sellerTalk(sales, "somebody")
	if other("accepter ABC123 20") != nil || other("prête ABC123") != nil {
		t.Fatal("not their order")
	}
	must(t, other("rupture ABC123"), "Je ne trouve pas")
}
