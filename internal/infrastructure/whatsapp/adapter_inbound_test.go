package whatsapp

import (
	"testing"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestParseInbound_KindsAndLanguage(t *testing.T) {
	body := []byte(`{"entry":[{"id":"waba","changes":[{"value":{"contacts":[{"wa_id":"243800000000"}],"messages":[
		{"from":"243800000000","id":"1","timestamp":"1790000000","type":"text","text":{"body":"bonjour"}},
		{"from":"243800000000","id":"2","timestamp":"1790000001","type":"reaction"},
		{"from":"243800000000","id":"3","timestamp":"1790000002","type":"sticker"},
		{"from":"243800000000","id":"4","timestamp":"1790000003","type":"interactive"}]}}]}]}`)
	a := NewAdapter(Config{})
	payload, err := a.ParsePayload(body)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, messages, err := a.ParseInbound(payload)
	if err != nil {
		t.Fatalf("an unknown kind must not refuse the webhook: %v", err)
	}
	want := []domain.MessageType{domain.MessageTypeText, domain.MessageTypeSystem, domain.MessageTypeSystem}
	if len(messages) != len(want) {
		t.Fatalf("expected %d messages (the reaction is ignored), got %d", len(want), len(messages))
	}
	for i, m := range messages {
		if m.Type != want[i] || m.Language != "" {
			t.Errorf("message %d: type %q language %q, want type %q and no language", i, m.Type, m.Language, want[i])
		}
	}
}
