package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// The shapes documented for Kapso's whatsapp.message.received, payload v2.
const (
	kapsoText = `{"message":{"id":"wamid.k1","timestamp":"1790000000","type":"text","from":"243800000000",
		"text":{"body":"bonjour"},"kapso":{"direction":"inbound","status":"received","origin":"cloud_api","has_media":false,"content":"bonjour"}},
		"conversation":{"id":"conv_1","phone_number":"+243 800 000 000","status":"active","metadata":{},"phone_number_id":"1428423093691742","kapso":{"messages_count":1}},
		"is_new_conversation":true,"phone_number_id":"1428423093691742"}`
	// Buffering on: several messages; the second has no "from".
	kapsoBatch = `{"type":"whatsapp.message.received","batch":true,"data":[
		{"message":{"id":"wamid.k2","timestamp":"1790000001","type":"text","from":"+243800000000","text":{"body":"un"}},"conversation":{"id":"conv_1"},"phone_number_id":"1428423093691742"},
		{"message":{"id":"wamid.k3","timestamp":"1790000002","type":"text","text":{"body":"deux"}},"conversation":{"id":"conv_1","phone_number":"+243 800 000 000"},"phone_number_id":"1428423093691742"}],
		"batch_info":{"size":2}}`
	kapsoOutbound = `{"message":{"id":"wamid.k4","timestamp":"1790000003","type":"text","to":"243800000000","text":{"body":"réponse"},"kapso":{"direction":"outbound"}},
		"conversation":{"id":"conv_1","phone_number":"243800000000"},"phone_number_id":"1428423093691742"}`
	kapsoHistory = `{"message":{"id":"wamid.k5","timestamp":"1690000000","type":"text","from":"243800000000","text":{"body":"ancien"},"kapso":{"direction":"inbound","origin":"history_sync"}},
		"conversation":{"id":"conv_1"},"phone_number_id":"1428423093691742"}`
	kapsoOtherEvent = `{"conversation":{"id":"conv_1","phone_number":"243800000000"},"phone_number_id":"1428423093691742"}`
)

func TestWebhookH_KapsoPayload(t *testing.T) {
	cases := []struct {
		name, body string
		texts      []string
	}{
		{"one message", kapsoText, []string{"bonjour"}},
		{"buffered messages", kapsoBatch, []string{"un", "deux"}},
		{"our own reply", kapsoOutbound, nil},
		{"imported history", kapsoHistory, nil},
		{"an event without a message", kapsoOtherEvent, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			adapter := whatsappinfra.NewAdapter(whatsappinfra.Config{KapsoWebhookSecret: "kapso-secret"})
			svc := &recordingService{adapter: adapter}
			req := httptest.NewRequest("POST", "/webhook", bytes.NewReader([]byte(c.body)))
			req.Header.Set("X-Webhook-Signature", makeHMAC("kapso-secret", []byte(c.body)))
			rec := httptest.NewRecorder()

			NewWhatsappHandler(svc, adapter).WebhookH(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if !reflect.DeepEqual(svc.texts, c.texts) {
				t.Errorf("messages processed: got %q, want %q", svc.texts, c.texts)
			}
			for i, account := range svc.waba {
				if account != "1428423093691742" || svc.sender[i] != "243800000000" {
					t.Errorf("got account %q sender %q, want the phone number ID and the sender's digits", account, svc.sender[i])
				}
			}
		})
	}
}
