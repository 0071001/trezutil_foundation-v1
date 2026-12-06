package api

import (
	"net/http"
	"strconv"
)

// boundedPage reads ?offset and ?limit with bounds: a limit above max is lowered to max, a missing or invalid one
// becomes def, and a deep offset is refused as the lowest page rather than read (deep paging is how a list is
// scraped or a database is made to work for nothing).
func boundedPage(r *http.Request, def, max int) (offset, limit int) {
	limit = def
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = n
	}
	if limit > max {
		limit = max
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && n > 0 && n <= maxPageOffset {
		offset = n
	}
	return offset, limit
}

const maxPageOffset = 10000
