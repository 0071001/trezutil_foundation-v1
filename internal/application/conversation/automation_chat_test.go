package conversation

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

type fakeAlerts struct{ list []domain.Automation }

func (f *fakeAlerts) Create(_ context.Context, user string, a domain.Automation) (*domain.Automation, error) {
	a.ID, a.UserID = domain.NewID(), user
	f.list = append(f.list, a)
	return &a, nil
}
func (f *fakeAlerts) Mine(context.Context, string) ([]domain.Automation, error) { return f.list, nil }
func (f *fakeAlerts) Delete(_ context.Context, _, id string) error {
	for i, a := range f.list {
		if a.ID == id {
			f.list = append(f.list[:i], f.list[i+1:]...)
		}
	}
	return nil
}

func TestPriceAlertsByWriting(t *testing.T) {
	desk := &fakeAlerts{}
	p := NewConversationProcessor(ProcessorConfig{}).WithAutomations(desk)
	cx := &domain.ConversationContext{Language: "fr"}
	say := func(text string) string {
		r, handled := p.automationChat(context.Background(), &domain.Conversation{ID: "c1"}, cx,
			&ProcessRequest{MessageText: text, Actor: domain.NewCommerceActor("u1", domain.ActorTypeCustomer)})
		if !handled {
			return ""
		}
		return r.Response.Text
	}
	for text, want := range map[string]domain.AutomationParams{
		"Préviens-moi quand ciment est à moins de 10 $":  {Query: "ciment", MaxMinor: 1000, Currency: "USD"},
		"alerte pour sac de riz sous 45000 fc":           {Query: "sac de riz", MaxMinor: 4500000, Currency: "CDF"},
		"prévenez-moi si un frigo coûte moins de 150,5 usd": {Query: "un frigo", MaxMinor: 15050, Currency: "USD"},
	} {
		desk.list = nil
		if got := say(text); !strings.Contains(got, "Alerte créée") || len(desk.list) != 1 || desk.list[0].Params != want {
			t.Errorf("%q: %q %+v", text, got, desk.list)
		}
	}
	desk.list = nil
	say("préviens-moi quand ciment est à moins de 10 $")
	if got := say("mes alertes"); !strings.Contains(got, "1. ciment à moins de 10 USD") {
		t.Errorf("list: %q", got)
	}
	if got := say("supprimer alerte 2"); !strings.Contains(got, "Aucune alerte") {
		t.Errorf("unknown number: %q", got)
	}
	if got := say("supprimer l'alerte 1"); !strings.Contains(got, "Supprimée") || len(desk.list) != 0 {
		t.Errorf("delete: %q %d", got, len(desk.list))
	}
	// Ordinary messages are not captured.
	for _, text := range []string{"je cherche du ciment à moins de 10 $", "préviens le livreur que je suis là", "bonjour"} {
		if got := say(text); got != "" {
			t.Errorf("%q was captured: %q", text, got)
		}
	}
}
