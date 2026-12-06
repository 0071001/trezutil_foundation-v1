package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/botguard"
)

type codeRequests struct {
	IdentityUseCases
	sent int
}

func (c *codeRequests) RequestOTP(context.Context, string) (string, int64, error) {
	c.sent++
	return "req-1", 1_900_000_000, nil
}

type verdict struct{ ok bool }

func (v verdict) Verify(context.Context, string, string) (bool, error) { return v.ok, nil }

func postCode(h *IdentityHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/request-otp", strings.NewReader(body))
	req.RemoteAddr = "198.51.100.7:4000"
	rec := httptest.NewRecorder()
	h.RequestOTPH(rec, req)
	return rec
}

func TestAFilledHoneypotIsAnsweredLikeSuccessButNothingIsSent(t *testing.T) {
	uc := &codeRequests{}
	rec := postCode(NewIdentityHandler(uc), `{"phone":"+243810000001","website":"http://spam.example"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "request_id") {
		t.Fatalf("a script must see a success: %d %s", rec.Code, rec.Body.String())
	}
	if uc.sent != 0 {
		t.Fatal("a code was sent for a honeypot hit")
	}
}

func TestChallengeAppearsOnlyPastTheFreeAllowance(t *testing.T) {
	uc := &codeRequests{}
	g := botguard.New(verdict{ok: true}, "SITEKEY", 2, zerolog.Nop())
	h := NewIdentityHandler(uc).WithBotGuard(g)
	for i := 0; i < 2; i++ {
		if rec := postCode(h, `{"phone":"+243810000001"}`); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	rec := postCode(h, `{"phone":"+243810000001"}`)
	if rec.Code != http.StatusPreconditionRequired || !strings.Contains(rec.Body.String(), "CHALLENGE_REQUIRED") || !strings.Contains(rec.Body.String(), "SITEKEY") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if uc.sent != 2 {
		t.Fatalf("a code was sent before the challenge was passed: %d", uc.sent)
	}
	if rec := postCode(h, `{"phone":"+243810000001","challenge_token":"solved"}`); rec.Code != http.StatusOK || uc.sent != 3 {
		t.Fatalf("solved challenge: %d sent=%d", rec.Code, uc.sent)
	}
}

func TestARefusedChallengeSendsNothing(t *testing.T) {
	uc := &codeRequests{}
	h := NewIdentityHandler(uc).WithBotGuard(botguard.New(verdict{ok: false}, "k", 1, zerolog.Nop()))
	postCode(h, `{"phone":"+243810000001"}`)
	rec := postCode(h, `{"phone":"+243810000001","challenge_token":"forged"}`)
	if rec.Code != http.StatusForbidden || uc.sent != 1 {
		t.Fatalf("got %d sent=%d", rec.Code, uc.sent)
	}
}
