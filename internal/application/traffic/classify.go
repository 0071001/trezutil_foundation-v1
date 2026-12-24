// Package traffic measures the audience of the site and the app without following anyone: no cookie, no stored
// address, no identifier that survives the day. It turns what a browser reports (a path, a referrer, a user agent)
// into the few coarse facts the reports need.
package traffic

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Channels a visit can come from.
const (
	ChannelDirect    = "direct"
	ChannelSearch    = "search"
	ChannelSocial    = "social"
	ChannelEmail     = "email"
	ChannelMessaging = "messaging"
	ChannelCampaign  = "campaign"
	ChannelReferral  = "referral"
	ChannelInternal  = "internal"
)

// Source is where a visit came from.
type Source struct {
	Channel  string
	Name     string // a site ("google"), or the utm_source of a campaign
	Medium   string
	Campaign string
}

// Campaign is what the address of the landing page says (utm_* parameters).
type Campaign struct{ Source, Medium, Name string }

var (
	searchEngines = map[string]string{"google": "google", "bing": "bing", "duckduckgo": "duckduckgo", "yahoo": "yahoo", "yandex": "yandex", "ecosia": "ecosia", "baidu": "baidu", "qwant": "qwant", "brave": "brave"}
	socialSites   = map[string]string{"facebook": "facebook", "fb": "facebook", "instagram": "instagram", "twitter": "x", "t.co": "x", "x.com": "x", "linkedin": "linkedin", "lnkd": "linkedin", "youtube": "youtube", "youtu.be": "youtube", "tiktok": "tiktok", "pinterest": "pinterest", "reddit": "reddit"}
	messaging     = map[string]string{"wa.me": "whatsapp", "whatsapp": "whatsapp", "telegram": "telegram", "t.me": "telegram"}
)

// SourceOf classifies a visit from its referrer, the address of the site itself and the campaign parameters. A campaign
// parameter wins over the referrer, since the person who set it knows better.
func SourceOf(referrer, ownHost string, c Campaign) Source {
	medium := strings.ToLower(strings.TrimSpace(c.Medium))
	name := clean(strings.ToLower(c.Source), 80)
	if name != "" || medium != "" || c.Name != "" {
		ch := ChannelCampaign
		switch medium {
		case "email", "e-mail", "newsletter":
			ch = ChannelEmail
		case "social", "social-media", "sm":
			ch = ChannelSocial
		case "cpc", "ppc", "paid", "paidsearch":
			ch = ChannelCampaign
		case "organic":
			ch = ChannelSearch
		}
		if m, ok := messaging[name]; ok && medium == "" {
			ch, name = ChannelMessaging, m
		}
		return Source{Channel: ch, Name: name, Medium: clean(medium, 40), Campaign: clean(c.Name, 80)}
	}
	host := hostOf(referrer)
	if host == "" {
		return Source{Channel: ChannelDirect}
	}
	if ownHost != "" && (host == ownHost || strings.TrimPrefix(host, "www.") == strings.TrimPrefix(ownHost, "www.")) {
		return Source{Channel: ChannelInternal}
	}
	for key, label := range searchEngines {
		if hasLabel(host, key) {
			return Source{Channel: ChannelSearch, Name: label}
		}
	}
	for key, label := range socialSites {
		if hasLabel(host, key) {
			return Source{Channel: ChannelSocial, Name: label}
		}
	}
	for key, label := range messaging {
		if hasLabel(host, key) {
			return Source{Channel: ChannelMessaging, Name: label}
		}
	}
	return Source{Channel: ChannelReferral, Name: clean(host, 80)}
}

// hasLabel reports whether host is key or ends with ".key" or has key as a whole dot-separated label (google.com,
// www.google.cd, l.facebook.com), so "notgoogle.com" is not Google.
func hasLabel(host, key string) bool {
	if strings.Contains(key, ".") {
		return host == key || strings.HasSuffix(host, "."+key)
	}
	for _, part := range strings.Split(host, ".") {
		if part == key {
			return true
		}
	}
	return false
}

func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

// ---- paths

var (
	uuidSegment = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	longSegment = regexp.MustCompile(`^[0-9a-zA-Z_-]{20,}$`)
	digits      = regexp.MustCompile(`\d{3,}`)
)

// Never recorded: administrators' screens, live tracking links (the address is the secret) and the sign-in flow's
// callbacks.
var ignoredPrefixes = []string{"/admin", "/suivi", "/auth", "/login/callback"}

// NormalizePath keeps the path of a page and nothing else: no query, no fragment, identifiers replaced by ":id". It
// reports false for what must not be recorded.
func NormalizePath(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" || raw[0] != '/' || len(raw) > 300 || strings.ContainsAny(raw, " \t\r\n\x00") {
		return "", false
	}
	segments := strings.Split(raw, "/")
	for i, s := range segments {
		switch {
		case uuidSegment.MatchString(s), longSegment.MatchString(s):
			segments[i] = ":id"
		case digits.MatchString(s):
			segments[i] = ":id"
		}
	}
	p := strings.Join(segments, "/")
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	p = strings.ToLower(p)
	for _, prefix := range ignoredPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return "", false
		}
	}
	return clean(p, 160), true
}

// ---- devices

// Device is what the user agent tells, coarsely.
type Device struct {
	Kind    string // desktop, mobile, tablet
	Browser string
	OS      string
	Bot     bool
}

var botWords = []string{"bot", "crawl", "spider", "slurp", "headless", "lighthouse", "pingdom", "uptime", "monitor", "curl/", "wget", "python-requests", "go-http-client", "okhttp", "facebookexternalhit", "preview", "scanner", "httpclient", "java/", "axios", "node-fetch"}

// ParseUserAgent reads the few things the reports need. An empty or robotic agent is flagged as a bot.
func ParseUserAgent(ua string) Device {
	l := strings.ToLower(ua)
	d := Device{Kind: "desktop"}
	if strings.TrimSpace(ua) == "" {
		d.Bot = true
		return d
	}
	for _, w := range botWords {
		if strings.Contains(l, w) {
			d.Bot = true
			return d
		}
	}
	switch {
	case strings.Contains(l, "ipad") || strings.Contains(l, "tablet") || (strings.Contains(l, "android") && !strings.Contains(l, "mobile")):
		d.Kind = "tablet"
	case strings.Contains(l, "mobi") || strings.Contains(l, "iphone") || strings.Contains(l, "android"):
		d.Kind = "mobile"
	}
	switch {
	case strings.Contains(l, "windows"):
		d.OS = "Windows"
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad") || strings.Contains(l, "ios"):
		d.OS = "iOS"
	case strings.Contains(l, "android"):
		d.OS = "Android"
	case strings.Contains(l, "mac os") || strings.Contains(l, "macintosh"):
		d.OS = "macOS"
	case strings.Contains(l, "cros"):
		d.OS = "ChromeOS"
	case strings.Contains(l, "linux"):
		d.OS = "Linux"
	}
	switch {
	case strings.Contains(l, "edg/") || strings.Contains(l, "edga/") || strings.Contains(l, "edgios/"):
		d.Browser = "Edge"
	case strings.Contains(l, "opr/") || strings.Contains(l, "opera"):
		d.Browser = "Opera"
	case strings.Contains(l, "samsungbrowser"):
		d.Browser = "Samsung Internet"
	case strings.Contains(l, "firefox/") || strings.Contains(l, "fxios"):
		d.Browser = "Firefox"
	case strings.Contains(l, "opera mini") || strings.Contains(l, "ucbrowser"):
		d.Browser = "Mobile browser"
	case strings.Contains(l, "chrome/") || strings.Contains(l, "crios"):
		d.Browser = "Chrome"
	case strings.Contains(l, "safari/"):
		d.Browser = "Safari"
	}
	if strings.Contains(l, "trezutil") {
		d.Browser = "Trezutil app"
	}
	return d
}

// ---- visitors

// Visitor is a stand-in for a person for one day only: a keyed hash of the day, the address and the browser. The key
// is secret and the day is part of the input, so the same person is a different visitor tomorrow, and the address cannot
// be recovered from what is stored.
func Visitor(secret []byte, day time.Time, ip, userAgent string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(day.Format("2006-01-02")))
	m.Write([]byte{0})
	m.Write([]byte(ip))
	m.Write([]byte{0})
	m.Write([]byte(userAgent))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// ---- free text

var emailLike = regexp.MustCompile(`[^\s@]+@[^\s@]+`)

// Term makes a search text storable: short, lowercase, and refused when it could identify someone (digits, an
// address, a link). It returns "" for what must not be kept.
func Term(raw string) string {
	s := strings.ToLower(strings.Join(strings.Fields(raw), " "))
	if s == "" || len([]rune(s)) > 40 || strings.ContainsAny(s, "0123456789") || emailLike.MatchString(s) || strings.Contains(s, "http") || strings.Contains(s, "www.") {
		return ""
	}
	return s
}

// clean trims, bounds and strips control characters.
func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

// Clean is clean, for the callers outside the package (vertical, category, language).
func Clean(s string, max int) string { return clean(s, max) }

// EventNames are the only named events the collector accepts: a name outside this list is dropped, so the table
// cannot be filled with arbitrary strings.
var EventNames = map[string]bool{
	"search": true, "offer_view": true, "cart_add": true, "negotiate": true, "checkout": true, "signup": true, "whatsapp_click": true,
}
