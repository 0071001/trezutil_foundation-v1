// Package botguard asks for a proof of humanity only when behaviour looks automated. Nobody sees a challenge on a
// normal visit: the first few requests from an address are free, and the challenge appears only past that.
package botguard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/packages/common"
)

var (
	// ErrChallengeRequired: past the free allowance, a solved challenge must accompany the request.
	ErrChallengeRequired = errors.New("a challenge is required")
	// ErrChallengeFailed: the challenge token was refused by the provider.
	ErrChallengeFailed = errors.New("the challenge was not passed")
)

// Verifier checks a challenge token with its provider.
type Verifier interface {
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

// Guard decides when a challenge is needed and checks it. A nil or unconfigured Guard lets everything through.
type Guard struct {
	verifier Verifier
	siteKey  string
	free     *common.WindowLimiter
	logger   zerolog.Logger
}

// New builds a Guard: freePer10Min requests per address per 10 minutes need no challenge. A nil verifier disables it.
func New(v Verifier, siteKey string, freePer10Min int, logger zerolog.Logger) *Guard {
	if freePer10Min <= 0 {
		freePer10Min = 3
	}
	return &Guard{verifier: v, siteKey: siteKey, free: common.NewWindowLimiter(freePer10Min, 10*time.Minute), logger: logger}
}

// Enabled reports whether challenges can be asked at all.
func (g *Guard) Enabled() bool { return g != nil && g.verifier != nil }

// SiteKey is the public key the browser widget needs.
func (g *Guard) SiteKey() string {
	if g == nil {
		return ""
	}
	return g.siteKey
}

// Check counts the request and, past the free allowance, requires a valid token. When the provider cannot be
// reached the request is let through (and logged): an outage at the provider must not lock people out of signing in;
// the per-address and per-phone limits still apply.
func (g *Guard) Check(ctx context.Context, ip, token string) error {
	if !g.Enabled() || g.free.Allow(ip) {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return ErrChallengeRequired
	}
	ok, err := g.verifier.Verify(ctx, token, ip)
	if err != nil {
		g.logger.Warn().Err(err).Msg("security: challenge provider unreachable; request let through")
		return nil
	}
	if !ok {
		g.logger.Warn().Str("event", "security.challenge_failed").Str("remote", ip).Msg("security: challenge refused")
		return ErrChallengeFailed
	}
	return nil
}

// Turnstile verifies Cloudflare Turnstile tokens.
type Turnstile struct {
	Secret   string
	Endpoint string // default: Cloudflare's siteverify
	Client   *http.Client
}

const turnstileEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

func (t *Turnstile) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	endpoint := t.Endpoint
	if endpoint == "" {
		endpoint = turnstileEndpoint
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	form := url.Values{"secret": {t.Secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return false, errors.New("turnstile: provider error")
	}
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<16)).Decode(&out); err != nil {
		return false, err
	}
	return out.Success, nil
}
