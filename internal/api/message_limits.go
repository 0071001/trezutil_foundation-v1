package api

import (
	"net/http"
	"time"

	"github.com/trezutil/trezutil/packages/auth"
	"github.com/trezutil/trezutil/packages/common"
)

// messageWindow is the period the message limits count over.
const messageWindow = 10 * time.Minute

// LimitMessages bounds how many messages the assistant takes from one person in ten minutes, because each may call a
// paid model. A signed-in person is counted by account; a guest by address, which phone operators share between many
// people, so the guest limit is the wider one. A limit of zero or less does not limit. It must run after the
// authentication middleware. Other requests, WhatsApp included, pass through.
func LimitMessages(guestLimit, userLimit int, next http.Handler) http.Handler {
	limiter := func(limit int) *common.WindowLimiter {
		if limit <= 0 {
			return nil
		}
		return common.NewWindowLimiter(limit, messageWindow)
	}
	guests, users := limiter(guestLimit), limiter(userLimit)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.URL.Path == "/api/v1/conversations/message" || r.URL.Path == "/api/v1/conversations/message/stream") {
			applied, key := users, auth.UserID(r.Context())
			if key == "" {
				applied, key = guests, common.ClientIP(r)
			}
			if applied != nil && !applied.Allow(key) {
				w.Header().Set("Retry-After", "600")
				writeJSON(w, ErrorResponse{Error: Error{Code: "RATE_LIMITED", Message: "Too many messages; try again in a few minutes"}}, http.StatusTooManyRequests)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
