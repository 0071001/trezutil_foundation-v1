package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// "whatsapp" is reserved for the signed webhook: over the web API it would let anyone open the conversation of a
// phone number. Both message routes refuse it before anything is processed.
func TestConversationAPI_RefusesTheWhatsAppChannel(t *testing.T) {
	h := NewConversationHandler(nil, zerolog.Nop()) // nothing may be reached
	for _, path := range []string{"/api/v1/conversations/message", "/api/v1/conversations/message/stream", "/api/v1/conversations"} {
		for _, channel := range []string{"whatsapp", "WhatsApp"} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"channel":"`+channel+`","sender_external_id":"WABA:+243810000001","message_text":"bonjour"}`))
			rec := httptest.NewRecorder()
			HandleConversationRoutes(h, rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_CHANNEL") {
				t.Errorf("%s %s: %d %s", path, channel, rec.Code, rec.Body)
			}
		}
	}
}

func TestClaimAPI_NeedsASession(t *testing.T) {
	h := NewConversationHandler(nil, zerolog.Nop())
	rec := httptest.NewRecorder()
	HandleConversationRoutes(h, rec, httptest.NewRequest(http.MethodPost, "/api/v1/conversations/claim", strings.NewReader(`{"sender_external_id":"x"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
