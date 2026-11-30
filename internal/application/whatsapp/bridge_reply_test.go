package whatsapp

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

func reply(text string, metadata map[string]interface{}) *domain.ConversationResponse {
	r := domain.NewConversationResponse(text, "fr")
	for k, v := range metadata {
		r.Metadata[k] = v
	}
	return r
}

// choices lists what a message offers as "title=id".
func choices(m whatsappinfra.OutboundMessage) string {
	var out []string
	for _, b := range m.Buttons {
		out = append(out, b.Title+"="+b.ID)
	}
	for _, s := range m.Sections {
		for _, r := range s.Rows {
			out = append(out, r.Title+"="+r.ID)
		}
	}
	return strings.Join(out, "; ")
}

func TestReplyMessages(t *testing.T) {
	confirm := reply("Il me faut votre accord.", nil)
	confirm.SetConfirmation(domain.ConversationConfirmation{ActionID: "act1", Summary: "ACTION_REQUIRES_CONFIRMATION"})
	place, photo, webp := "Gombe", "https://example.com/villa.jpg", "https://example.com/villa.webp"
	search := reply("1. Villa\n2. Studio", map[string]interface{}{
		"suggestions": []string{"Parle-moi du numéro 1", "Montre les moins chers d’abord"},
		"result_data": map[string]interface{}{"items": []domain.SearchResult{
			{ListingID: "uuid-1", Title: "Villa", PriceAmount: 500, PriceCurrency: "USD", PrimaryMediaURL: &photo, Location: &domain.SearchResultLocation{Neighborhood: &place}},
			{ListingID: "uuid-2", Title: "Studio", PrimaryMediaURL: &webp},
		}},
	})

	cases := []struct {
		name     string
		response *domain.ConversationResponse
		kind     string
		choices  string
	}{
		{"plain text", reply("Bonjour", nil), "text", ""},
		{"confirmation buttons name their action", confirm, whatsappinfra.OutboundReplyButtons,
			"Oui, confirmer=confirm:act1:oui; Non, annuler=confirm:act1:non"},
		{"short suggestions are buttons", reply("Combien ?", map[string]interface{}{"suggestions": []string{"1", "2"}}),
			whatsappinfra.OutboundReplyButtons, "1=say:1; 2=say:2"},
		{"long suggestions are a list", reply("Que cherchez-vous ?", map[string]interface{}{"suggestions": []string{"Un appartement de deux chambres"}}),
			whatsappinfra.OutboundList, "Un appartement de deux chambres=say:Un appartement de deux chambres"},
		{"dates are a list", reply("Quand ?", map[string]interface{}{conversation.DateOptionsKey: []conversation.DateOption{{Title: "Demain", Value: "2026-12-01 14:00"}}}),
			whatsappinfra.OutboundList, "Demain=say:2026-12-01 14:00"},
		{"results are a list", search, whatsappinfra.OutboundList,
			"1. Villa=say:Parle-moi du numéro 1; 2. Studio=say:Parle-moi du numéro 2; Montre les moins chers d’abord=say:Montre les moins chers d’abord"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			messages := replyMessages(c.response, nil)
			if len(messages) != 1 || messages[0].Type != c.kind {
				t.Fatalf("got %+v, want one %q message", messages, c.kind)
			}
			if got := choices(messages[0]); got != c.choices {
				t.Errorf("choices: got %q, want %q", got, c.choices)
			}
			shown := messages[0].Text + messages[0].Body + choices(messages[0])
			if strings.Contains(shown, "uuid") || strings.Contains(shown, "ACTION_") || !utf8.ValidString(shown) {
				t.Errorf("internal data in the reply: %q", shown)
			}
		})
	}
	if got := replyMessages(domain.NewConversationResponse("", "fr"), nil); len(got) != 0 {
		t.Errorf("an empty response sends nothing, got %+v", got)
	}

	photos := (&Bridge{}).photos(context.Background(), search)
	if len(photos) != 1 || photos[0].ImageURL != photo || photos[0].Body != "1. Villa — 500 USD · Gombe" {
		t.Errorf("photos: got %+v, want the JPEG of result 1 only", photos)
	}
}
