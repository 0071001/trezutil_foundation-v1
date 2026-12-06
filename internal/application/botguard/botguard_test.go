package botguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
)

type fakeVerifier struct {
	ok  bool
	err error
	n   int
}

func (f *fakeVerifier) Verify(context.Context, string, string) (bool, error) { f.n++; return f.ok, f.err }

func TestNobodyIsChallengedWithinTheFreeAllowance(t *testing.T) {
	v := &fakeVerifier{ok: true}
	g := New(v, "site", 3, zerolog.Nop())
	for i := 0; i < 3; i++ {
		if err := g.Check(context.Background(), "1.1.1.1", ""); err != nil {
			t.Fatalf("request %d challenged: %v", i+1, err)
		}
	}
	if v.n != 0 {
		t.Fatal("the provider must not be called inside the free allowance")
	}
}

func TestPastTheAllowanceATokenIsRequiredAndChecked(t *testing.T) {
	v := &fakeVerifier{ok: true}
	g := New(v, "site", 1, zerolog.Nop())
	_ = g.Check(context.Background(), "2.2.2.2", "")
	if err := g.Check(context.Background(), "2.2.2.2", ""); !errors.Is(err, ErrChallengeRequired) {
		t.Fatalf("got %v", err)
	}
	if err := g.Check(context.Background(), "2.2.2.2", "tok"); err != nil {
		t.Fatalf("a valid token must pass: %v", err)
	}
	v.ok = false
	if err := g.Check(context.Background(), "2.2.2.2", "bad"); !errors.Is(err, ErrChallengeFailed) {
		t.Fatalf("got %v", err)
	}
	// Another address is not affected by the first one's history.
	if err := g.Check(context.Background(), "3.3.3.3", ""); err != nil {
		t.Fatalf("another address was challenged: %v", err)
	}
}

func TestAProviderOutageDoesNotLockPeopleOut(t *testing.T) {
	g := New(&fakeVerifier{err: errors.New("down")}, "site", 1, zerolog.Nop())
	_ = g.Check(context.Background(), "4.4.4.4", "")
	if err := g.Check(context.Background(), "4.4.4.4", "tok"); err != nil {
		t.Fatalf("outage must fail open: %v", err)
	}
}

func TestADisabledGuardNeverChallenges(t *testing.T) {
	g := New(nil, "", 1, zerolog.Nop())
	for i := 0; i < 20; i++ {
		if err := g.Check(context.Background(), "5.5.5.5", ""); err != nil {
			t.Fatal(err)
		}
	}
	var none *Guard
	if err := none.Check(context.Background(), "x", ""); err != nil || none.Enabled() {
		t.Fatal("nil guard must be inert")
	}
}

func TestTurnstileSendsTheSecretAndReadsTheVerdict(t *testing.T) {
	var gotSecret, gotResp, gotIP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotSecret, gotResp, gotIP = r.Form.Get("secret"), r.Form.Get("response"), r.Form.Get("remoteip")
		_, _ = w.Write([]byte(`{"success": ` + map[bool]string{true: "true", false: "false"}[gotResp == "good"] + `}`))
	}))
	defer srv.Close()
	ts := &Turnstile{Secret: "s3cret", Endpoint: srv.URL}
	if ok, err := ts.Verify(context.Background(), "good", "9.9.9.9"); err != nil || !ok {
		t.Fatalf("good: %v %v", ok, err)
	}
	if ok, _ := ts.Verify(context.Background(), "bad", ""); ok {
		t.Fatal("bad token accepted")
	}
	if gotSecret != "s3cret" || gotIP != "" && gotIP != "9.9.9.9" {
		t.Fatalf("form: %q %q", gotSecret, gotIP)
	}
	srv.Close()
	if _, err := ts.Verify(context.Background(), "x", ""); err == nil {
		t.Fatal("an unreachable provider must be an error, not a verdict")
	}
}
