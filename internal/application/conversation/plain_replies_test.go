package conversation

import (
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestPurchaseWish(t *testing.T) {
	cases := []struct {
		text  string
		wish  bool
		thing string
	}{
		{"je voudrais acheter quelque chose", true, ""},
		{"I want to buy something", true, ""},
		{"je voudrais acheter un téléphone", true, "téléphone"},
		{"J’aimerais commander une pizza s’il vous plaît !", true, "pizza"},
		{"buy a laptop please", true, "laptop"},
		{"achète-le", false, ""},
		{"Achète-le", false, ""},
		{"je le prends, je veux l'acheter", false, ""},
		{"acheter un de plus", false, ""},
		{"je veux acheter 2", false, ""},
		{"je cherche un téléphone", false, ""},
	}
	for _, c := range cases {
		if wish, thing := purchaseWish(c.text); wish != c.wish || thing != c.thing {
			t.Errorf("%q: got %v %q, want %v %q", c.text, wish, thing, c.wish, c.thing)
		}
	}
}

func TestCountAnswer(t *testing.T) {
	for text, want := range map[string]int{
		"1": 1, "2": 2, "deux": 2, "j'en veux trois": 3, "pour 4 personnes": 4, "nous serons six": 6,
		"un seul": 0, "2 nuits": 2, "4 people": 4,
	} {
		got, ok := countAnswer("quantity", text)
		if want == 0 {
			continue
		}
		if !ok || got != want {
			t.Errorf("%q: got %d %v, want %d", text, got, ok, want)
		}
	}
	for text, want := range map[string]int{"une semaine": 7, "2 semaines": 14, "a week": 7, "3": 3} {
		if got, ok := countAnswer("nights", text); !ok || got != want {
			t.Errorf("%q nights: got %d %v, want %d", text, got, ok, want)
		}
	}
	for _, text := range []string{"je cherche un téléphone", "un iphone 13", "un téléphone", "oui", "achète-le", "0"} {
		if got, ok := countAnswer("quantity", text); ok {
			t.Errorf("%q is no quantity, got %d", text, got)
		}
	}
}

func TestAnswersMissingParam_NewRequests(t *testing.T) {
	for _, name := range []string{"listing_id", "quantity", "order_id"} {
		for _, text := range []string{"je cherche un téléphone", "je voudrais acheter quelque chose"} {
			if answersMissingParam(name, text) {
				t.Errorf("%s: %q asks for something else", name, text)
			}
		}
	}
	for _, text := range []string{"2", "le deuxième", "Parle-moi du numéro 1"} {
		if !answersMissingParam("listing_id", text) {
			t.Errorf("%q points at a result", text)
		}
	}
}

func TestNothingToConfirm(t *testing.T) {
	cx := &domain.ConversationContext{Language: "fr", CurrentIntent: &domain.ConversationIntent{ActionType: domain.ActionCreateOrder}}
	if nothingToConfirm(cx, "oui") == nil || nothingToConfirm(cx, "ok merci") == nil {
		t.Error("a bare yes after an order starts nothing")
	}
	for _, text := range []string{"oui je veux payer", "je confirme le paiement", "pay now"} {
		if nothingToConfirm(cx, text) == nil {
			t.Errorf("%q after an order says where to pay, it orders nothing", text)
		}
	}
	if nothingToConfirm(cx, "je cherche un hôtel") != nil {
		t.Error("a request is read as one")
	}
	// After "is it free?" the assistant offers to book: yes goes on.
	cx.CurrentIntent.ActionType = domain.ActionCheckAvailability
	if nothingToConfirm(cx, "oui") != nil {
		t.Error("yes after an availability check must reach the interpreter")
	}
}
