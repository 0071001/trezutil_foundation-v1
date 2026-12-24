package traffic

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSourceOf(t *testing.T) {
	const own = "trezutil.com"
	cases := []struct {
		name, referrer string
		c              Campaign
		want           Source
	}{
		{"no referrer is direct", "", Campaign{}, Source{Channel: ChannelDirect}},
		{"google", "https://www.google.com/", Campaign{}, Source{Channel: ChannelSearch, Name: "google"}},
		{"google in Congo", "https://www.google.cd/search?q=x", Campaign{}, Source{Channel: ChannelSearch, Name: "google"}},
		{"bing", "https://www.bing.com/", Campaign{}, Source{Channel: ChannelSearch, Name: "bing"}},
		{"facebook link shim", "https://l.facebook.com/l.php?u=x", Campaign{}, Source{Channel: ChannelSocial, Name: "facebook"}},
		{"instagram", "https://l.instagram.com/", Campaign{}, Source{Channel: ChannelSocial, Name: "instagram"}},
		{"x short link", "https://t.co/abc", Campaign{}, Source{Channel: ChannelSocial, Name: "x"}},
		{"whatsapp link", "https://wa.me/243810000000", Campaign{}, Source{Channel: ChannelMessaging, Name: "whatsapp"}},
		{"own site is internal", "https://trezutil.com/fr/guides/", Campaign{}, Source{Channel: ChannelInternal}},
		{"own site with www", "https://www.trezutil.com/", Campaign{}, Source{Channel: ChannelInternal}},
		{"another site is a referral", "https://blog.example.org/post", Campaign{}, Source{Channel: ChannelReferral, Name: "blog.example.org"}},
		{"a lookalike is not google", "https://notgoogle.com/", Campaign{}, Source{Channel: ChannelReferral, Name: "notgoogle.com"}},
		{"a campaign wins over the referrer", "https://www.google.com/", Campaign{Source: "Newsletter", Medium: "email", Name: "noel"}, Source{Channel: ChannelEmail, Name: "newsletter", Medium: "email", Campaign: "noel"}},
		{"paid campaign", "", Campaign{Source: "fb", Medium: "cpc", Name: "lancement"}, Source{Channel: ChannelCampaign, Name: "fb", Medium: "cpc", Campaign: "lancement"}},
		{"social medium", "", Campaign{Source: "instagram", Medium: "social"}, Source{Channel: ChannelSocial, Name: "instagram", Medium: "social"}},
	}
	for _, tc := range cases {
		if got := SourceOf(tc.referrer, own, tc.c); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestNormalizePath(t *testing.T) {
	cases := map[string]string{
		"/":                           "/",
		"/fr/guides/":                 "/fr/guides",
		"/FR/Guides?utm_source=x#top": "/fr/guides",
		"/c/0e6a1c1e-1c0b-4f26-9d27-8b1c3b7f4d1a": "/c/:id",
		"/purchases/123456":                       "/purchases/:id",
		"/negotiations/abcdefghijklmnopqrstu":     "/negotiations/:id",
		"/suppliers":                              "/suppliers",
	}
	for in, want := range cases {
		got, ok := NormalizePath(in)
		if !ok || got != want {
			t.Errorf("NormalizePath(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "no-slash", "/admin", "/admin/traffic", "/suivi/abc", "/suivi", "/auth/google/callback", "/a b", "/" + strings.Repeat("x", 400)} {
		if got, ok := NormalizePath(in); ok {
			t.Errorf("NormalizePath(%q) = %q, must not be recorded", in, got)
		}
	}
}

func TestParseUserAgent(t *testing.T) {
	const (
		androidChrome = "Mozilla/5.0 (Linux; Android 13; SM-A135F) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"
		iphoneSafari  = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1"
		winEdge       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0"
		macFirefox    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:121.0) Gecko/20100101 Firefox/121.0"
		ipad          = "Mozilla/5.0 (iPad; CPU OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1"
	)
	cases := []struct {
		ua                string
		kind, browser, os string
	}{
		{androidChrome, "mobile", "Chrome", "Android"},
		{iphoneSafari, "mobile", "Safari", "iOS"},
		{winEdge, "desktop", "Edge", "Windows"},
		{macFirefox, "desktop", "Firefox", "macOS"},
		{ipad, "tablet", "Safari", "iOS"},
	}
	for _, tc := range cases {
		d := ParseUserAgent(tc.ua)
		if d.Bot || d.Kind != tc.kind || d.Browser != tc.browser || d.OS != tc.os {
			t.Errorf("%q: got %+v", tc.ua[:40], d)
		}
	}
	for _, ua := range []string{"", "Googlebot/2.1 (+http://www.google.com/bot.html)", "curl/8.4.0", "Mozilla/5.0 (compatible; bingbot/2.0)", "Lighthouse", "python-requests/2.31", "facebookexternalhit/1.1"} {
		if !ParseUserAgent(ua).Bot {
			t.Errorf("%q must be a bot", ua)
		}
	}
}

func TestVisitorChangesEveryDayAndHidesTheAddress(t *testing.T) {
	secret := []byte("s3cret")
	d1 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	a := Visitor(secret, d1, "41.0.0.1", "ua")
	if a != Visitor(secret, d1.Add(5*time.Hour), "41.0.0.1", "ua") {
		t.Fatal("the same person on the same day must be the same visitor")
	}
	if a == Visitor(secret, d1.AddDate(0, 0, 1), "41.0.0.1", "ua") {
		t.Fatal("the same person must be another visitor tomorrow")
	}
	if a == Visitor(secret, d1, "41.0.0.2", "ua") || a == Visitor(secret, d1, "41.0.0.1", "other") {
		t.Fatal("different people must be different visitors")
	}
	if a == Visitor([]byte("another"), d1, "41.0.0.1", "ua") {
		t.Fatal("the key must matter")
	}
	if len(a) != 32 || strings.Contains(a, "41.0.0.1") {
		t.Fatalf("visitor = %q", a)
	}
}

func TestTermRefusesWhatCouldIdentifySomeone(t *testing.T) {
	for in, want := range map[string]string{"  Ciment  Gris ": "ciment gris", "Hôtel Gombe": "hôtel gombe", "": ""} {
		if got := Term(in); got != want {
			t.Errorf("Term(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"appelle 0810000000", "jean@mail.com", "https://x.com/abc", "www.site.cd", strings.Repeat("a", 41), "ciment 50kg"} {
		if got := Term(in); got != "" {
			t.Errorf("Term(%q) = %q, must be refused", in, got)
		}
	}
}

// ---- collector

type memStore struct{ events []Event }

func (m *memStore) Insert(_ context.Context, e Event) error {
	m.events = append(m.events, e)
	return nil
}
func (m *memStore) Report(context.Context, time.Time, int) (*Report, error) { return &Report{}, nil }
func (m *memStore) Purge(_ context.Context, before time.Time) (int, error) {
	kept, n := m.events[:0], 0
	for _, e := range m.events {
		if e.At.Before(before) {
			n++
		} else {
			kept = append(kept, e)
		}
	}
	m.events = kept
	return n, nil
}

const chrome = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

func newCollector() (*Collector, *memStore) {
	s := &memStore{}
	return NewCollector(s, []byte("k")).WithClock(func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }), s
}

func TestCollectRecordsAViewWithItsSource(t *testing.T) {
	c, s := newCollector()
	ok, err := c.Collect(context.Background(), Input{Kind: "view", Path: "/fr/guides/?utm_source=x", Referrer: "https://www.google.com/", Lang: "fr-CD", IP: "41.1.1.1", UserAgent: chrome, Country: "cd", OwnHost: "trezutil.com", SignedIn: true})
	if err != nil || !ok || len(s.events) != 1 {
		t.Fatalf("ok=%v err=%v events=%d", ok, err, len(s.events))
	}
	e := s.events[0]
	if e.Path != "/fr/guides" || e.Source.Channel != ChannelSearch || e.Source.Name != "google" || e.Lang != "fr" || e.Country != "CD" || e.Device.Browser != "Chrome" || !e.SignedIn {
		t.Fatalf("event = %+v", e)
	}
	if strings.Contains(e.Visitor, "41.1.1.1") || len(e.Visitor) != 32 {
		t.Fatalf("visitor = %q", e.Visitor)
	}
}

func TestCollectDropsWhatMustNotBeRecorded(t *testing.T) {
	c, s := newCollector()
	base := Input{Kind: "view", Path: "/", IP: "1.1.1.1", UserAgent: chrome}
	drop := map[string]func(Input) Input{
		"a robot":          func(i Input) Input { i.UserAgent = "Googlebot/2.1"; return i },
		"do not track":     func(i Input) Input { i.OptedOut = true; return i },
		"an admin screen":  func(i Input) Input { i.Path = "/admin/traffic"; return i },
		"a tracking link":  func(i Input) Input { i.Path = "/suivi/secret-token"; return i },
		"an unknown event": func(i Input) Input { i.Kind, i.Name = "event", "drop_table"; return i },
		"an unknown kind":  func(i Input) Input { i.Kind = "heartbeat"; return i },
		"a malformed path": func(i Input) Input { i.Path = "no-slash"; return i },
	}
	for name, mod := range drop {
		if ok, err := c.Collect(context.Background(), mod(base)); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v, must be dropped silently", name, ok, err)
		}
	}
	if len(s.events) != 0 {
		t.Fatalf("%d events stored", len(s.events))
	}
	if ok, _ := NewCollector(s, nil).Collect(context.Background(), base); ok {
		t.Fatal("without a key nothing may be recorded")
	}
}

func TestCollectEventKeepsInterestsButNoPersonalText(t *testing.T) {
	c, s := newCollector()
	c.Collect(context.Background(), Input{Kind: "event", Name: "search", Path: "/c/0e6a1c1e-1c0b-4f26-9d27-8b1c3b7f4d1a", Vertical: "retail", Category: "Matériaux", Term: "ciment gris", IP: "1.1.1.1", UserAgent: chrome})
	c.Collect(context.Background(), Input{Kind: "event", Name: "search", Path: "/", Term: "appelle moi au 0810000000", IP: "1.1.1.1", UserAgent: chrome})
	if len(s.events) != 2 {
		t.Fatalf("events = %d", len(s.events))
	}
	if e := s.events[0]; e.Name != "search" || e.Vertical != "RETAIL" || e.Category != "Matériaux" || e.Term != "ciment gris" || e.Path != "/c/:id" {
		t.Fatalf("event = %+v", e)
	}
	if s.events[1].Term != "" {
		t.Fatalf("a term with digits was kept: %q", s.events[1].Term)
	}
}

func TestPurgeDeletesOnlyOldEvents(t *testing.T) {
	c, s := newCollector()
	now := c.now()
	s.events = []Event{{At: now.Add(-200 * 24 * time.Hour)}, {At: now.Add(-10 * 24 * time.Hour)}}
	if n, _ := c.Purge(context.Background()); n != 1 || len(s.events) != 1 {
		t.Fatalf("purged %d, left %d", n, len(s.events))
	}
}
