package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireUserForRefusesAnonymousBeforeTheHandlerRuns(t *testing.T) {
	ran := false
	h := RequireUserFor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ran = true }),
		func(r *http.Request) bool { return r.URL.Path != "/open" })
	for path, want := range map[string]int{"/closed": 401, "/open": 200} {
		ran = false
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want || (want == 401 && ran) {
			t.Fatalf("%s: %d ran=%v", path, rec.Code, ran)
		}
	}
	// A signed-in caller goes through.
	req := httptest.NewRequest("GET", "/closed", nil)
	req = req.WithContext(WithPrincipal(req.Context(), Principal{UserID: "u1"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !ran {
		t.Fatalf("signed-in caller: %d", rec.Code)
	}
}
