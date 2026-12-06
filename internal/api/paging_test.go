package api

import (
	"net/http/httptest"
	"testing"
)

func TestPageParamsBoundsEveryValue(t *testing.T) {
	for _, c := range []struct {
		q          string
		off, limit int
	}{
		{"", 0, 20},
		{"limit=5&offset=40", 40, 5},
		{"limit=100000", 0, 100},
		{"limit=-3&offset=-9", 0, 20},
		{"limit=abc&offset=xyz", 0, 20},
		{"limit=0", 0, 20},
		{"offset=999999999", 0, 20},
	} {
		off, limit := boundedPage(httptest.NewRequest("GET", "/x?"+c.q, nil), 20, 100)
		if off != c.off || limit != c.limit {
			t.Errorf("%q: got offset=%d limit=%d, want %d %d", c.q, off, limit, c.off, c.limit)
		}
	}
}
