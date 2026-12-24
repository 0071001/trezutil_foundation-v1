package api

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/traffic"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/common"
)

// TrafficHandler serves the audience measurement.
//
//	POST /api/v1/traffic/collect          public: one page view or one named action, sent by the site itself
//	GET  /api/v1/admin/traffic?days=30    administrators and operators: who comes, from where, for what
//
// The collector keeps no cookie and no address (see traffic.Visitor), answers 204 whatever it did with the event, and
// refuses silently robots, Do Not Track and Global Privacy Control, administrators' screens and tracking links.
type TrafficHandler struct {
	collector *traffic.Collector
	store     traffic.Store
	users     domain.UserRepository
	limiter   *common.WindowLimiter
	logger    zerolog.Logger
	now       func() time.Time
	// countryHeader names the header a trusted proxy sets with the visitor's country (CF-IPCountry behind
	// Cloudflare). Empty: the country is not recorded, since an arbitrary header could be forged.
	countryHeader string
	ownHost       string
}

// NewTrafficHandler builds the handler. publicURL is the site's address, to tell its own pages from other sites.
func NewTrafficHandler(collector *traffic.Collector, store traffic.Store, users domain.UserRepository, publicURL, countryHeader string, logger zerolog.Logger) *TrafficHandler {
	host := ""
	if u, err := url.Parse(publicURL); err == nil {
		host = strings.ToLower(u.Hostname())
	}
	return &TrafficHandler{collector: collector, store: store, users: users, limiter: common.NewWindowLimiter(120, time.Minute), logger: logger, now: time.Now,
		countryHeader: strings.TrimSpace(countryHeader), ownHost: host}
}

// WithClock replaces the clock (tests).
func (h *TrafficHandler) WithClock(now func() time.Time) *TrafficHandler { h.now = now; return h }

// Register mounts the routes.
func (h *TrafficHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/traffic/collect", h.collect)
	mux.HandleFunc("GET /api/v1/admin/traffic", h.AdminH())
}

// RunPurge deletes what is past its retention (the daily job).
func (h *TrafficHandler) RunPurge(ctx context.Context) {
	if n, err := h.collector.Purge(ctx); err != nil {
		h.logger.Warn().Err(err).Msg("traffic purge failed")
	} else if n > 0 {
		h.logger.Info().Int("events", n).Msg("old audience events deleted")
	}
}

type collectBody struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Referrer    string `json:"referrer"`
	UTMSource   string `json:"utm_source"`
	UTMMedium   string `json:"utm_medium"`
	UTMCampaign string `json:"utm_campaign"`
	Lang        string `json:"lang"`
	Vertical    string `json:"vertical"`
	Category    string `json:"category"`
	Term        string `json:"term"`
	SignedIn    bool   `json:"signed_in"`
}

func (h *TrafficHandler) collect(w http.ResponseWriter, r *http.Request) {
	ip := common.ClientIP(r)
	if !h.limiter.Allow(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var b collectBody
	if err := readJSONBody(r, &b); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// A page of another site posting here is noise; the site itself and the native apps (localhost) are not.
	if origin := r.Header.Get("Origin"); origin != "" && h.ownHost != "" {
		if u, err := url.Parse(origin); err != nil || (!sameSite(u.Hostname(), h.ownHost) && u.Hostname() != "localhost") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	in := traffic.Input{
		Kind: b.Kind, Name: b.Name, Path: b.Path, Referrer: b.Referrer, UTMSource: b.UTMSource, UTMMedium: b.UTMMedium, UTMName: b.UTMCampaign,
		Lang: b.Lang, Vertical: b.Vertical, Category: b.Category, Term: b.Term, SignedIn: b.SignedIn,
		IP: ip, UserAgent: r.UserAgent(), OwnHost: h.ownHost,
		OptedOut: r.Header.Get("DNT") == "1" || r.Header.Get("Sec-GPC") == "1",
	}
	if h.countryHeader != "" {
		in.Country = r.Header.Get(h.countryHeader)
	}
	if _, err := h.collector.Collect(r.Context(), in); err != nil {
		// Measuring the audience must never disturb the visitor: the failure is logged and the answer stays 204.
		h.logger.Warn().Err(err).Msg("audience event not recorded")
	}
	w.WriteHeader(http.StatusNoContent)
}

func sameSite(host, own string) bool {
	host, own = strings.ToLower(host), strings.ToLower(own)
	return host == own || strings.TrimPrefix(host, "www.") == strings.TrimPrefix(own, "www.")
}

// AdminH handles GET /api/v1/admin/traffic.
func (h *TrafficHandler) AdminH() http.HandlerFunc {
	return RequireRoles(h.users, func(w http.ResponseWriter, r *http.Request) {
		days := atoiClamp(r.URL.Query().Get("days"), 30, domain.MinAnalyticsDays, domain.MaxAnalyticsDays)
		rep, err := h.store.Report(r.Context(), h.now(), days)
		if err != nil {
			h.logger.Error().Err(err).Msg("traffic report failed")
			writeJSON(w, ErrorResponse{Error: Error{Code: "TRAFFIC_FAILED", Message: "The audience figures could not be loaded"}}, http.StatusInternalServerError)
			return
		}
		writeJSON(w, trafficJSON(rep), http.StatusOK)
	}, domain.RoleAdmin, domain.RoleOperator)
}

func trafficJSON(r *traffic.Report) map[string]interface{} {
	list := func(v []traffic.Ranked) []traffic.Ranked {
		if v == nil {
			return []traffic.Ranked{}
		}
		return v
	}
	return map[string]interface{}{
		"timezone": domain.AnalyticsTimeZone, "days": r.Days, "from": r.From, "to": r.To,
		"current": r.Current, "previous": r.Previous, "series": r.Series, "by_hour": r.ByHour, "funnel": r.Funnel,
		"top_pages": list(r.TopPages), "entry_pages": list(r.EntryPages), "channels": list(r.Channels), "sources": list(r.Sources),
		"campaigns": list(r.Campaigns), "countries": list(r.Countries), "devices": list(r.Devices), "browsers": list(r.Browsers),
		"systems": list(r.Systems), "languages": list(r.Languages), "verticals": list(r.Verticals), "categories": list(r.Categories),
		"terms": list(r.Terms), "events": list(r.EventCounts),
		// What the figures are, said by the server so no screen has to guess.
		"notes": map[string]string{
			"visitors": "A visitor is counted once per day: the identifier changes every day by design, so someone who comes on three days counts three times.",
			"country":  "The country is recorded only when the proxy in front of the site provides it.",
		},
	}
}

// CountryHeaderFromEnv is the header named by ANALYTICS_COUNTRY_HEADER, if any.
func CountryHeaderFromEnv() string { return os.Getenv("ANALYTICS_COUNTRY_HEADER") }
