package gateway

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/packages/common"
	"github.com/trezutil/trezutil/packages/observability"
)

// Edge rate limiting. One limiter per class of request, keyed by client address, so an abusive script is slowed
// down before it reaches any service, whatever the service. Limits are per minute, per address, and configurable:
// RATE_LIMIT_<CLASS>=<n> (0 turns a class off). The defaults are deliberately high: they stop scripts, not people
// sharing a mobile network address. The sign-in endpoints keep their own, stricter, per-phone and per-address limits.
//
// The counters live in this process. With one gateway (today's topology) that is exact; with several, each applies
// its own limit, so the edge (Cloudflare rules, docs/security/INFRASTRUCTURE_HARDENING.md) stays the shared layer.
const (
	classAuth   = "AUTH"   // sign-in, refresh, code requests
	classUpload = "UPLOAD" // photos
	classWrite  = "WRITE"  // orders, payments, deliveries and every other change
	classPublic = "PUBLIC" // search, offers, categories, photos: what a scraper wants
	classOther  = "OTHER"  // everything else under /api/v1
)

var defaultRateLimits = map[string]int{
	classAuth:   40,
	classUpload: 30,
	classWrite:  90,
	classPublic: 240,
	classOther:  600,
}

// RateLimitsFromEnv reads RATE_LIMIT_<CLASS> overrides; a missing or invalid value keeps the default.
func RateLimitsFromEnv() map[string]int {
	out := map[string]int{}
	for class := range defaultRateLimits {
		if v := strings.TrimSpace(os.Getenv("RATE_LIMIT_" + class)); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				out[class] = n
			}
		}
	}
	return out
}

type edgeLimits struct {
	byClass map[string]*common.WindowLimiter
}

func newEdgeLimits(overrides map[string]int) *edgeLimits {
	e := &edgeLimits{byClass: map[string]*common.WindowLimiter{}}
	for class, def := range defaultRateLimits {
		n := def
		if v, ok := overrides[class]; ok {
			n = v
		}
		if n > 0 {
			e.byClass[class] = common.NewWindowLimiter(n, time.Minute)
		}
	}
	return e
}

// requestClass sorts a request under /api/v1 into its class. The empty class is exempt: provider webhooks must
// never be refused by the gateway (their own signature and replay checks protect them), and nothing else is.
func requestClass(r *http.Request) string {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/api/v1/webhooks/"):
		return ""
	// Reading one's own account is done at every page load by someone already signed in: counting it with the sign-ins
	// would show "sign in" to people sharing an address, as mobile subscribers do.
	case r.Method == http.MethodGet && p == "/api/v1/auth/users/me":
		return classOther
	case strings.HasPrefix(p, "/api/v1/auth"):
		return classAuth
	case r.Method == http.MethodPost && strings.HasPrefix(p, "/api/v1/listing-images"):
		return classUpload
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		for _, prefix := range []string{
			"/api/v1/search", "/api/v1/listings", "/api/v1/categories", "/api/v1/verticals",
			"/api/v1/food/nearby", "/api/v1/food/restaurants", "/api/v1/listing-images", "/api/v1/site", "/api/v1/hotels", "/api/v1/exchange-rate", "/api/v1/delivery/track",
		} {
			if strings.HasPrefix(p, prefix) {
				return classPublic
			}
		}
		return classOther
	case r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete:
		// The delivery position reports of an open tracking page are frequent by design.
		if strings.HasPrefix(p, "/api/v1/delivery/position/") || strings.HasPrefix(p, "/api/v1/delivery/track/") {
			return classOther
		}
		return classWrite
	}
	return classOther
}

// allow reports whether the request is within its class limit; it answers the 429 itself when it is not.
func (g *Gateway) allowRate(w http.ResponseWriter, r *http.Request) bool {
	if g.limits == nil {
		return true
	}
	class := requestClass(r)
	if class == "" {
		return true
	}
	l := g.limits.byClass[class]
	if l == nil || l.Allow(class+"|"+clientIP(r)) {
		return true
	}
	observability.SecurityEvents.Inc("edge_rate_limited")
	g.logger.Warn().Str("class", class).Str("remote", clientIP(r)).Str("path", r.URL.Path).Msg("security: edge rate limit reached")
	w.Header().Set("Retry-After", "60")
	g.writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests; slow down and try again shortly", r)
	return false
}
