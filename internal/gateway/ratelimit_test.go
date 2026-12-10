package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/packages/observability"
)

func limitedGateway(limits map[string]int) *Gateway {
	return New(Config{RateLimits: limits, Upstreams: map[string]*Upstream{}}, zerolog.Nop())
}

func hit(g *Gateway, method, path, ip string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	g.apiRouter(rec, req)
	return rec.Code
}

func TestRequestClass(t *testing.T) {
	cases := []struct{ method, path, want string }{
		{"POST", "/api/v1/webhooks/whatsapp", ""},
		{"POST", "/api/v1/webhooks/payments/stripe", ""},
		{"POST", "/api/v1/auth/phone/request", classAuth},
		// Reading one's own account is not a sign-in; changing it still counts with them.
		{"GET", "/api/v1/auth/users/me", classOther},
		{"PUT", "/api/v1/auth/users/me", classAuth},
		{"POST", "/api/v1/listing-images", classUpload},
		{"GET", "/api/v1/listing-images/abc", classPublic},
		{"GET", "/api/v1/search", classPublic},
		{"GET", "/api/v1/delivery/track/tok", classPublic},
		{"POST", "/api/v1/delivery/track/tok", classOther},
		{"POST", "/api/v1/orders", classWrite},
		{"GET", "/api/v1/orders", classOther},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, nil)
		if got := requestClass(req); got != c.want {
			t.Errorf("%s %s: class %q, want %q", c.method, c.path, got, c.want)
		}
	}
}

func TestEdgeLimitRefusesAfterTheLimitPerAddress(t *testing.T) {
	g := limitedGateway(map[string]int{classPublic: 3})
	for i := 0; i < 3; i++ {
		if code := hit(g, "GET", "/api/v1/search", "10.0.0.1"); code == http.StatusTooManyRequests {
			t.Fatalf("request %d refused too early", i+1)
		}
	}
	if code := hit(g, "GET", "/api/v1/search", "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("4th request: %d, want 429", code)
	}
	// Another address, behind the same gateway, is not affected.
	if code := hit(g, "GET", "/api/v1/search", "10.0.0.2"); code == http.StatusTooManyRequests {
		t.Fatal("a different address was refused")
	}
	// Another class has its own counter.
	if code := hit(g, "GET", "/api/v1/orders", "10.0.0.1"); code == http.StatusTooManyRequests {
		t.Fatal("a different class was refused")
	}
}

func TestEdgeLimitNeverRefusesWebhooks(t *testing.T) {
	g := limitedGateway(map[string]int{classWrite: 1, classOther: 1, classPublic: 1})
	for i := 0; i < 20; i++ {
		if code := hit(g, "POST", "/api/v1/webhooks/whatsapp", "10.0.0.9"); code == http.StatusTooManyRequests {
			t.Fatalf("webhook %d refused by the edge limiter", i+1)
		}
	}
}

func TestEdgeLimitAnswerCarriesRetryAfter(t *testing.T) {
	g := limitedGateway(map[string]int{classWrite: 1})
	hit(g, "POST", "/api/v1/orders", "10.0.0.3")
	req := httptest.NewRequest("POST", "/api/v1/orders", nil)
	req.RemoteAddr = "10.0.0.3:1"
	rec := httptest.NewRecorder()
	g.apiRouter(rec, req)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "RATE_LIMITED") {
		t.Fatalf("got %d %q retry=%q", rec.Code, rec.Body.String(), rec.Header().Get("Retry-After"))
	}
}

func TestEdgeLimitZeroTurnsAClassOff(t *testing.T) {
	g := limitedGateway(map[string]int{classPublic: 0})
	for i := 0; i < 500; i++ {
		if hit(g, "GET", "/api/v1/search", "10.0.0.4") == http.StatusTooManyRequests {
			t.Fatal("limit 0 should disable the class")
		}
	}
}

func TestEdgeLimitIgnoresForgedForwardedFor(t *testing.T) {
	// With no trusted proxy configured, a client cannot dodge the limit by rotating X-Forwarded-For values:
	// the key is the last entry, which the gateway's own proxy appended.
	g := limitedGateway(map[string]int{classPublic: 2})
	var last int
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("GET", "/api/v1/search", nil)
		req.RemoteAddr = "10.0.0.5:1"
		req.Header.Set("X-Forwarded-For", "9.9.9."+string(rune('1'+i)))
		rec := httptest.NewRecorder()
		g.apiRouter(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("rotating X-Forwarded-For dodged the limit (last status %d)", last)
	}
}

func TestEdgeLimitBehindOneProxyKeysOnTheAddressItAppended(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	g := limitedGateway(map[string]int{classPublic: 2})
	call := func(real, forged string) int {
		req := httptest.NewRequest("GET", "/api/v1/search", nil)
		req.RemoteAddr = "172.18.0.1:1"
		req.Header.Set("X-Forwarded-For", forged+", "+real) // the proxy appended the real address last
		rec := httptest.NewRecorder()
		g.apiRouter(rec, req)
		return rec.Code
	}
	call("203.0.113.7", "1.1.1.1")
	call("203.0.113.7", "2.2.2.2")
	if code := call("203.0.113.7", "3.3.3.3"); code != http.StatusTooManyRequests {
		t.Fatalf("forging the first entry dodged the limit: %d", code)
	}
	if code := call("203.0.113.8", "1.1.1.1"); code == http.StatusTooManyRequests {
		t.Fatal("another real client was refused")
	}
}

func TestEdgeLimitCountsASecurityEvent(t *testing.T) {
	before := observability.SecurityEvents.Value("edge_rate_limited")
	g := limitedGateway(map[string]int{classWrite: 1})
	hit(g, "POST", "/api/v1/orders", "10.9.9.9")
	hit(g, "POST", "/api/v1/orders", "10.9.9.9")
	if got := observability.SecurityEvents.Value("edge_rate_limited"); got != before+1 {
		t.Fatalf("security events: %v, want %v", got, before+1)
	}
}
