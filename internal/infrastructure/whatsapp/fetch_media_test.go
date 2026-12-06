package whatsapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchMediaFollowsAnIdOrAnAddress(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "key" {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/media-1": // Meta style: the id gives an address
			_, _ = w.Write([]byte(`{"url":"` + srv.URL + `/file/photo.jpg"}`))
		case "/file/photo.jpg":
			_, _ = w.Write([]byte("PICTURE"))
		case "/big":
			_, _ = w.Write(make([]byte, maxMediaBytes+10))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := NewSender(SenderConfig{BaseURL: srv.URL, PhoneNumberID: "1", APIKey: "key"})
	ctx := context.Background()

	if data, err := s.FetchMedia(ctx, "media-1", ""); err != nil || string(data) != "PICTURE" {
		t.Fatalf("by id: %q %v", data, err)
	}
	if data, err := s.FetchMedia(ctx, "", srv.URL+"/file/photo.jpg"); err != nil || string(data) != "PICTURE" {
		t.Fatalf("by address: %q %v", data, err)
	}
	if _, err := s.FetchMedia(ctx, "", srv.URL+"/big"); err == nil {
		t.Error("an oversized file was taken")
	}
	if _, err := s.FetchMedia(ctx, "", srv.URL+"/missing"); err == nil {
		t.Error("a refused download is an error")
	}
	if _, err := s.FetchMedia(ctx, "", ""); err == nil {
		t.Error("nothing to fetch")
	}
}
