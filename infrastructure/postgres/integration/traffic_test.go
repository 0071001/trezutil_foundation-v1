package integration

import (
	"context"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application/traffic"
)

// The audience reports on real PostgreSQL (migration 000063): visitor-days, sessions and bounces, where visits come
// from (the first page of the day), what visitors look for, the funnel, Kinshasa day boundaries, a quiet day that is a
// real zero, the previous window, and the purge.
func TestTraffic_ReportsFromAKnownAudience(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := postgres.NewTrafficStore(db.DB)
	zone, _ := time.LoadLocation("Africa/Kinshasa")
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, zone)
	at := func(daysAgo int, hour, min int) time.Time {
		return time.Date(2026, 12, 24, hour, min, 0, 0, zone).AddDate(0, 0, -daysAgo)
	}
	chrome := traffic.Device{Kind: "desktop", Browser: "Chrome", OS: "Windows"}
	phone := traffic.Device{Kind: "mobile", Browser: "Chrome", OS: "Android"}
	add := func(e traffic.Event) {
		t.Helper()
		if err := store.Insert(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	view := func(v string, when time.Time, path string, src traffic.Source, dev traffic.Device, country string) {
		add(traffic.Event{At: when, Visitor: v, Kind: "view", Path: path, Source: src, Device: dev, Country: country, Lang: "fr"})
	}
	action := func(v string, when time.Time, name, vertical, category, term string) {
		add(traffic.Event{At: when, Visitor: v, Kind: "event", Name: name, Path: "/", Source: traffic.Source{Channel: "internal"}, Device: chrome, Vertical: vertical, Category: category, Term: term})
	}
	google := traffic.Source{Channel: "search", Name: "google"}
	fb := traffic.Source{Channel: "social", Name: "facebook"}
	direct := traffic.Source{Channel: "direct"}
	camp := traffic.Source{Channel: "campaign", Name: "newsletter", Medium: "email", Campaign: "noel"}

	// Today. A (Google, desktop, Kinshasa): home, a search, an offer, the cart: one session, three pages... and a checkout.
	view("a1", at(0, 9, 0), "/", google, chrome, "CD")
	action("a1", at(0, 9, 2), "search", "RETAIL", "Matériaux", "ciment")
	view("a1", at(0, 9, 4), "/c/:id", google, chrome, "CD")
	action("a1", at(0, 9, 5), "offer_view", "RETAIL", "Matériaux", "")
	action("a1", at(0, 9, 8), "cart_add", "RETAIL", "Matériaux", "")
	action("a1", at(0, 9, 12), "checkout", "", "", "")
	// B (Facebook, phone): one page only, a bounce.
	view("b1", at(0, 10, 0), "/fr/guides", fb, phone, "CD")
	// C (a campaign, phone): a first visit, then comes back two hours later: two sessions.
	view("c1", at(0, 8, 0), "/", camp, phone, "FR")
	view("c1", at(0, 8, 1), "/fr/guides", camp, phone, "FR")
	view("c1", at(0, 11, 0), "/", camp, phone, "FR")
	// D (direct, no country): a view that only exists as a search, hotel.
	view("d1", at(0, 12, 0), "/", direct, chrome, "")
	action("d1", at(0, 12, 1), "search", "HOTEL", "", "hôtel gombe")

	// Kinshasa day boundary: 23:30 UTC the day before is 00:30 Kinshasa today.
	view("e1", time.Date(2026, 12, 23, 23, 30, 0, 0, time.UTC), "/", direct, chrome, "CD")
	// Yesterday (the day is quiet for nobody but one visitor), and two days ago: nothing (a real zero).
	view("f1", at(1, 14, 0), "/", google, chrome, "CD")
	// The previous window (days 30-59 ago).
	view("p1", at(40, 10, 0), "/", google, chrome, "CD")
	view("p2", at(41, 10, 0), "/", fb, chrome, "CD")
	// Old data beyond retention.
	view("o1", at(300, 10, 0), "/", google, chrome, "CD")

	r, err := store.Report(ctx, now, 30)
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if r.From != "2026-11-25" || r.To != "2026-12-24" || len(r.Series) != 30 {
		t.Fatalf("window = %s..%s, %d days", r.From, r.To, len(r.Series))
	}
	// Visitor-days: a1 b1 c1 d1 e1 (today) + f1 (yesterday) = 6. Views: 2+1+3+1+1+1 = 9.
	c := r.Current
	if c.Visitors != 6 || c.Views != 9 || c.Events != 5 {
		t.Fatalf("current totals = %+v", c)
	}
	// Sessions: a1 1, b1 1, c1 2, d1 1, e1 1, f1 1 = 7. Bounces: b1, c1's second session, e1, f1 = 4 (a1 and d1 acted).
	if c.Sessions != 7 {
		t.Fatalf("sessions = %d", c.Sessions)
	}
	if want := 4.0 / 7.0; c.BounceRate < want-0.001 || c.BounceRate > want+0.001 {
		t.Fatalf("bounce rate = %v, want %v", c.BounceRate, want)
	}
	if r.Previous.Visitors != 2 || r.Previous.Views != 2 {
		t.Fatalf("previous = %+v (the old data beyond the window must not count)", r.Previous)
	}

	// The day series: today has 5 visitors (e1 counted today in Kinshasa), yesterday 1 (f1), a quiet day is a real zero.
	last := r.Series[len(r.Series)-1]
	if last.Date != "2026-12-24" || last.Visitors != 5 || last.Views != 8 {
		t.Fatalf("today = %+v", last)
	}
	if y := r.Series[len(r.Series)-2]; y.Visitors != 1 || y.Views != 1 {
		t.Fatalf("yesterday = %+v", y)
	}
	if q := r.Series[len(r.Series)-3]; q.Visitors != 0 || q.Views != 0 {
		t.Fatalf("a quiet day = %+v", q)
	}
	if r.ByHour[9] != 2 || r.ByHour[0] != 1 {
		t.Fatalf("by hour: 9h=%d 0h=%d", r.ByHour[9], r.ByHour[0])
	}

	count := func(list []traffic.Ranked, label string) int {
		for _, x := range list {
			if x.Label == label {
				return x.Count
			}
		}
		return -1
	}
	// Sources are attributed to the first page of each visitor-day.
	if count(r.Channels, "search") != 2 || count(r.Channels, "social") != 1 || count(r.Channels, "campaign") != 1 || count(r.Channels, "direct") != 2 {
		t.Fatalf("channels = %+v", r.Channels)
	}
	if count(r.Sources, "google") != 2 || count(r.Campaigns, "noel") != 1 {
		t.Fatalf("sources = %+v campaigns = %+v", r.Sources, r.Campaigns)
	}
	if count(r.Countries, "CD") != 4 || count(r.Countries, "FR") != 1 || count(r.Countries, "") != 1 {
		t.Fatalf("countries = %+v", r.Countries)
	}
	if count(r.Devices, "mobile") != 2 || count(r.Devices, "desktop") != 4 {
		t.Fatalf("devices = %+v", r.Devices)
	}
	// Interests: what visitors searched and opened.
	if count(r.Verticals, "RETAIL") != 2 || count(r.Verticals, "HOTEL") != 1 || count(r.Categories, "Matériaux") != 2 {
		t.Fatalf("verticals = %+v categories = %+v", r.Verticals, r.Categories)
	}
	if count(r.Terms, "ciment") != 1 || count(r.Terms, "hôtel gombe") != 1 {
		t.Fatalf("terms = %+v", r.Terms)
	}
	if count(r.TopPages, "/") != 6 || r.TopPages[0].Label != "/" || r.TopPages[0].Extra != 5 {
		t.Fatalf("top pages = %+v", r.TopPages)
	}
	if count(r.EntryPages, "/") != 5 || count(r.EntryPages, "/fr/guides") != 1 {
		t.Fatalf("entry pages = %+v", r.EntryPages)
	}
	// The funnel counts visitor-days: 6 visited, 2 searched, 1 opened an offer, 1 added to the cart, 1 checked out.
	want := []int{6, 2, 1, 1, 1}
	for i, s := range r.Funnel {
		if s.Count != want[i] {
			t.Fatalf("funnel = %+v", r.Funnel)
		}
	}

	// A window with no audience at all is zeros and empty lists, not an error.
	empty, err := store.Report(ctx, now.AddDate(0, 0, 400), 7)
	if err != nil || empty.Current.Visitors != 0 || len(empty.Series) != 7 || empty.TopPages == nil {
		t.Fatalf("empty window: %+v %v", empty, err)
	}

	// Retention.
	collector := traffic.NewCollector(store, []byte("k")).WithClock(func() time.Time { return now })
	n, err := collector.Purge(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge deleted %d: %v", n, err)
	}
}
