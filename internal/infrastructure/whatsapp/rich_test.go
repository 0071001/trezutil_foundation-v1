package whatsapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

// fakeAPI records what is sent and refuses the kind named in refuse.
func fakeAPI(t *testing.T, refuse string) (*Sender, *[]string) {
	var sent []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(body, &m); err != nil {
			t.Error(err)
		}
		sent = append(sent, string(body))
		if m.Type == refuse {
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	return NewSender(SenderConfig{BaseURL: server.URL, PhoneNumberID: "n", APIKey: "k"}), &sent
}

func TestSender_RichMessages(t *testing.T) {
	messages := []OutboundMessage{
		{Type: OutboundImage, ImageURL: "https://example.com/a.jpg", Body: "1. Villa"},
		{Type: OutboundList, Body: "Résultats", ListButton: "Voir les choix", Sections: []OutboundSection{{Title: "Résultats", Rows: []OutboundRow{
			{ID: "say:1", Title: "Un titre beaucoup trop long pour une ligne"}}}}},
		{Type: OutboundReplyButtons, Body: "Confirmer ?", Buttons: []OutboundButton{{ID: "confirm:a:oui", Title: "Oui"}}},
	}
	sender, sent := fakeAPI(t, "")
	if err := sender.SendOutbound(context.Background(), "+243800000000", messages); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`"image":{"caption":"1. Villa","link":"https://example.com/a.jpg"}`,
		`"rows":[{"id":"say:1","title":"Un titre beaucoup trop…"}]`,
		`"buttons":[{"reply":{"id":"confirm:a:oui","title":"Oui"},"type":"reply"}]`,
	}
	if len(*sent) != len(want) {
		t.Fatalf("sent %d messages, want %d: %v", len(*sent), len(want), *sent)
	}
	for i, w := range want {
		if !strings.Contains((*sent)[i], w) {
			t.Errorf("message %d: %s does not contain %s", i, (*sent)[i], w)
		}
	}

	// Refused buttons are written out as text; the refusal is reported.
	sender, sent = fakeAPI(t, "interactive")
	err := sender.SendOutbound(context.Background(), "+243800000000", messages[2:])
	if err == nil || len(*sent) != 2 || !strings.Contains((*sent)[1], `Confirmer ?\n• Oui`) {
		t.Errorf("fallback: err %v, sent %v", err, *sent)
	}

	// A refused photo does not stop the reply.
	sender, sent = fakeAPI(t, "image")
	if err := sender.SendOutbound(context.Background(), "+243800000000", messages[:2]); err == nil || len(*sent) != 2 {
		t.Errorf("refused photo: err %v, sent %d", err, len(*sent))
	}

	// A long text goes on its own before its choices.
	sender, sent = fakeAPI(t, "")
	long := OutboundMessage{Type: OutboundReplyButtons, Body: strings.Repeat("a", 1100), Prompt: "Choisissez :", Buttons: []OutboundButton{{ID: "say:1", Title: "1"}}}
	if err := sender.SendOutbound(context.Background(), "+243800000000", []OutboundMessage{long}); err != nil || len(*sent) != 2 || !strings.Contains((*sent)[1], `"text":"Choisissez :"`) {
		t.Errorf("long body: err %v, sent %d", err, len(*sent))
	}
}

func TestParseInbound_TappedChoices(t *testing.T) {
	body := []byte(`{"entry":[{"id":"waba","changes":[{"value":{"contacts":[{"wa_id":"243800000000"}],"messages":[
		{"from":"243800000000","id":"1","timestamp":"1790000000","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"confirm:act:1:oui","title":"Oui, confirmer"}}},
		{"from":"243800000000","id":"2","timestamp":"1790000001","type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":"say:2026-12-01 14:00","title":"Demain"}}},
		{"from":"243800000000","id":"3","timestamp":"1790000002","type":"button","button":{"text":"Voir","payload":"x"}}]}}]}]}`)
	a := NewAdapter(Config{})
	payload, err := a.ParsePayload(body)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, messages, err := a.ParseInbound(payload)
	if err != nil || len(messages) != 3 {
		t.Fatalf("got %d messages, %v", len(messages), err)
	}
	want := []struct{ text, action string }{{"oui", "act:1"}, {"2026-12-01 14:00", ""}, {"Voir", ""}}
	for i, w := range want {
		m := messages[i]
		action, _ := m.Content.Data[AnswersActionKey].(string)
		if m.Type != domain.MessageTypeText || m.Content.Text != w.text || action != w.action {
			t.Errorf("message %d: %q %q action %q, want %+v", i, m.Type, m.Content.Text, action, w)
		}
	}
}
