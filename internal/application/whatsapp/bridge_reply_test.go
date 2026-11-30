package whatsapp

import (
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestReplyMessages(t *testing.T) {
	results := domain.NewConversationResponse("Voici 1 option :\n1. Villa — 500 USD", "fr")
	results.AddCard(domain.ConversationCard{ID: "listing-uuid", Title: "Villa", Data: map[string]interface{}{"listing_id": "listing-uuid", "position": 1}})

	confirm := func(text, language string) *domain.ConversationResponse {
		r := domain.NewConversationResponse(text, language)
		r.SetConfirmation(domain.ConversationConfirmation{ActionID: "action-uuid", Summary: "ACTION_REQUIRES_CONFIRMATION"})
		return r
	}

	cases := []struct {
		name     string
		response *domain.ConversationResponse
		want     string
	}{
		{"results are listed once, without cards", results, "Voici 1 option :\n1. Villa — 500 USD"},
		{"french confirmation says how to answer", confirm("Il me faut votre accord.", "fr"),
			"Il me faut votre accord.\nRépondez « oui » pour confirmer ou « non » pour annuler."},
		{"english confirmation says how to answer", confirm("I need your go-ahead.", "en"),
			"I need your go-ahead.\nReply “yes” to confirm or “no” to cancel."},
		{"not twice", confirm("Juste un oui ou un non.", "fr"), "Juste un oui ou un non."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			messages := replyMessages(c.response)
			if len(messages) != 1 || messages[0].Text != c.want {
				t.Fatalf("got %+v, want one message %q", messages, c.want)
			}
			if strings.Contains(messages[0].Text, "uuid") || strings.Contains(messages[0].Text, "ACTION_") {
				t.Errorf("internal data in the reply: %q", messages[0].Text)
			}
		})
	}
	if got := replyMessages(domain.NewConversationResponse("", "fr")); len(got) != 0 {
		t.Errorf("an empty response sends nothing, got %+v", got)
	}
}
