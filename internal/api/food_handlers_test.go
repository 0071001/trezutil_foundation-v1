package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/application/food"
)

// Anonymous visitors reach "near me" and a restaurant page; everything else asks them to sign in, before any lookup.
func TestFoodRoutesAnonymousAccess(t *testing.T) {
	mux := http.NewServeMux()
	NewFoodHandler(food.New(nil, nil)).Register(mux)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/food/mine"},
		{"GET", "/api/v1/food/restaurants/s1/manage"},
		{"PUT", "/api/v1/food/restaurants/s1"},
		{"PUT", "/api/v1/food/restaurants/s1/hours"},
		{"PUT", "/api/v1/food/restaurants/s1/closures"},
		{"POST", "/api/v1/food/restaurants/s1/accepting"},
		{"POST", "/api/v1/food/restaurants/s1/submit"},
		{"POST", "/api/v1/food/restaurants/s1/sections"},
		{"DELETE", "/api/v1/food/restaurants/s1/sections/x"},
		{"PUT", "/api/v1/food/restaurants/s1/dishes/l1"},
		{"POST", "/api/v1/food/restaurants/s1/dishes/l1/available"},
		{"GET", "/api/v1/food/admin/pending"},
		{"POST", "/api/v1/food/admin/restaurants/s1/approve"},
	} {
		if rec := call(c.method, c.path, `{}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: %d, want 401", c.method, c.path, rec.Code)
		}
	}
	// "Near me" without a usable position is refused clearly (and never reaches the database).
	for _, q := range []string{"", "?lat=abc&lng=1", "?lat=0&lng=0", "?lat=99&lng=15"} {
		if rec := call("GET", "/api/v1/food/nearby"+q, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("nearby %q: %d, want 400", q, rec.Code)
		}
	}
}
