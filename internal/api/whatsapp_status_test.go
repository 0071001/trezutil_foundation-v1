package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

type recordedStatuses []string

func (s *recordedStatuses) MessageStatus(_ context.Context, id, status, code string) {
	*s = append(*s, id+" "+status+" "+code)
}

// Statuses are only read from a signed webhook, and the webhook behind receives the body untouched.
func TestWithDeliveryStatuses(t *testing.T) {
	const secret = "status-secret"
	body := `{"entry":[{"id":"WABA","changes":[{"value":{"statuses":[{"id":"wamid.1","status":"delivered"},{"id":"wamid.2","status":"failed","errors":[{"code":131026}]}]}}]}]}`
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	for name, c := range map[string]struct {
		signature string
		want      string
	}{
		"signed":   {signature, "wamid.1 delivered ,wamid.2 failed 131026"},
		"unsigned": {"", ""},
		"forged":   {"sha256=00", ""},
	} {
		var seen recordedStatuses
		var received string
		h := WithDeliveryStatuses(whatsappinfra.NewAdapter(whatsappinfra.Config{WebhookSecret: secret}), &seen, func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			received = string(raw)
			w.WriteHeader(http.StatusTeapot)
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/whatsapp", strings.NewReader(body))
		if c.signature != "" {
			req.Header.Set("X-Hub-Signature-256", c.signature)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if got := strings.Join(seen, ","); got != c.want || received != body || rec.Code != http.StatusTeapot {
			t.Errorf("%s: statuses %q, body kept %v, answer %d", name, got, received == body, rec.Code)
		}
	}
}
