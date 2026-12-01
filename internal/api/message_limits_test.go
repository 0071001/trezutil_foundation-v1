package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLimitMessagesPerGuestAddress(t *testing.T) {
	served := 0
	h := LimitMessages(2, 5, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ }))
	call := func(method, path, address string) int {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = address + ":4000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i, want := range []int{200, 200, 429} {
		if got := call("POST", "/api/v1/conversations/message", "10.0.0.1"); got != want {
			t.Fatalf("message %d: %d, want %d", i+1, got, want)
		}
	}
	if got := call("POST", "/api/v1/conversations/message/stream", "10.0.0.1"); got != 429 {
		t.Errorf("the streamed route shares the limit: %d", got)
	}
	if got := call("POST", "/api/v1/conversations/message", "10.0.0.2"); got != 200 {
		t.Errorf("another address has its own count: %d", got)
	}
	for _, c := range [][2]string{{"GET", "/api/v1/conversations"}, {"POST", "/api/v1/webhooks/whatsapp"}, {"POST", "/api/v1/conversations/c1/confirm"}} {
		if got := call(c[0], c[1], "10.0.0.1"); got != 200 {
			t.Errorf("%s %s is not limited: %d", c[0], c[1], got)
		}
	}
	if served != 6 {
		t.Errorf("requests served: %d", served)
	}
}

func TestLimitMessagesOffWhenZero(t *testing.T) {
	h := LimitMessages(0, 0, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for i := 0; i < 300; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/conversations/message", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("message %d: %d", i+1, w.Code)
		}
	}
}
