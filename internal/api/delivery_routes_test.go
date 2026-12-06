package api

import (
	"net/http"
	"testing"
)

// Registering the routes panics on a conflict between two patterns, so this keeps the route table honest.
func TestDeliveryRoutesDoNotConflict(t *testing.T) {
	mux := http.NewServeMux()
	NewDeliveryHandler(nil).Register(mux)
	for path, want := range map[string]string{
		"GET /api/v1/delivery/mine":                       "/api/v1/delivery/mine",
		"GET /api/v1/delivery/couriers/me":                "/api/v1/delivery/couriers/me",
		"GET /api/v1/delivery/abc":                        "/api/v1/delivery/{id}",
		"POST /api/v1/delivery/abc/ready":                 "/api/v1/delivery/{id}/{step}",
		"POST /api/v1/delivery/abc/courier/claim":         "/api/v1/delivery/{id}/courier/{step}",
		"POST /api/v1/delivery/couriers/me/online":        "/api/v1/delivery/couriers/me/online",
		"POST /api/v1/delivery/admin/couriers/c1/approve": "/api/v1/delivery/admin/couriers/{id}/approve",
	} {
		method, p := path[:len(path)-len(path[indexSpace(path)+1:])-1], path[indexSpace(path)+1:]
		req, _ := http.NewRequest(method, p, nil)
		_, pattern := mux.Handler(req)
		if pattern != method+" "+want {
			t.Errorf("%s -> %q, want %q", path, pattern, method+" "+want)
		}
	}
}

func indexSpace(s string) int {
	for i := range s {
		if s[i] == ' ' {
			return i
		}
	}
	return -1
}
