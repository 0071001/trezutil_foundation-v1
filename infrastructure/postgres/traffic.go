package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/trezutil/trezutil/internal/application/traffic"
)

// TrafficStore implements traffic.Store (migration 000063). Days are Africa/Kinshasa days, a day without audience is
// a real zero, and "visitor" is the daily hash described in the migration: a person counts once per day.
type TrafficStore struct {
	db   *sql.DB
	zone *time.Location
}

// NewTrafficStore creates the store.
func NewTrafficStore(db *sql.DB) *TrafficStore {
	zone, err := time.LoadLocation("Africa/Kinshasa")
	if err != nil {
		zone = time.FixedZone("WAT", 3600)
	}
	return &TrafficStore{db: db, zone: zone}
}

var _ traffic.Store = (*TrafficStore)(nil)

// Insert records one event.
func (s *TrafficStore) Insert(ctx context.Context, e traffic.Event) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO traffic_events
		(occurred_at, visitor, kind, name, path, channel, source, medium, campaign, country, device, browser, os, lang, vertical, category, term, signed_in)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		e.At, e.Visitor, e.Kind, e.Name, e.Path, e.Source.Channel, e.Source.Name, e.Source.Medium, e.Source.Campaign, e.Country,
		e.Device.Kind, e.Device.Browser, e.Device.OS, e.Lang, e.Vertical, e.Category, e.Term, e.SignedIn)
	return err
}

// Purge deletes the events older than the cut-off.
func (s *TrafficStore) Purge(ctx context.Context, before time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM traffic_events WHERE occurred_at < $1`, before)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// trafficWindow is [from, to) in absolute time, from the first Kinshasa midnight of the trafficWindow to the next one after its last day.
type trafficWindow struct{ from, to time.Time }

func (s *TrafficStore) midnight(t time.Time) time.Time {
	l := t.In(s.zone)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, s.zone)
}

// eventsCTE is the events of a trafficWindow, with their Kinshasa day.
const eventsCTE = `e AS (SELECT *, (occurred_at AT TIME ZONE 'Africa/Kinshasa')::date AS d FROM traffic_events WHERE occurred_at >= $1 AND occurred_at < $2)`

// landingCTE is the first page seen by each visitor each day: where that day's visit came from.
const landingCTE = `land AS (SELECT DISTINCT ON (visitor, d) * FROM e WHERE kind = 'view' ORDER BY visitor, d, occurred_at)`

// Report computes the audience of the last `days` days and of the same number of days before.
func (s *TrafficStore) Report(ctx context.Context, now time.Time, days int) (*traffic.Report, error) {
	today := s.midnight(now)
	cur := trafficWindow{from: today.AddDate(0, 0, -(days - 1)), to: today.AddDate(0, 0, 1)}
	prev := trafficWindow{from: cur.from.AddDate(0, 0, -days), to: cur.from}
	r := &traffic.Report{Days: days, From: cur.from.Format("2006-01-02"), To: today.Format("2006-01-02")}

	var err error
	if r.Current, err = s.totals(ctx, cur); err != nil {
		return nil, fmt.Errorf("totals: %w", err)
	}
	if r.Previous, err = s.totals(ctx, prev); err != nil {
		return nil, fmt.Errorf("previous totals: %w", err)
	}
	if r.Series, err = s.series(ctx, cur); err != nil {
		return nil, fmt.Errorf("series: %w", err)
	}
	if r.ByHour, err = s.byHour(ctx, cur); err != nil {
		return nil, fmt.Errorf("hours: %w", err)
	}
	if r.Funnel, err = s.funnel(ctx, cur); err != nil {
		return nil, fmt.Errorf("funnel: %w", err)
	}
	lists := []struct {
		dst   *[]traffic.Ranked
		query string
	}{
		{&r.TopPages, `WITH ` + eventsCTE + ` SELECT path, '', count(*), count(DISTINCT visitor) FROM e WHERE kind = 'view' GROUP BY path ORDER BY 3 DESC, 1 LIMIT 15`},
		{&r.EntryPages, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT path, '', count(*), 0 FROM land GROUP BY path ORDER BY 3 DESC, 1 LIMIT 10`},
		{&r.Channels, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT channel, '', count(*), 0 FROM land GROUP BY channel ORDER BY 3 DESC, 1`},
		{&r.Sources, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT source, channel, count(*), 0 FROM land WHERE source <> '' GROUP BY source, channel ORDER BY 3 DESC, 1 LIMIT 15`},
		{&r.Campaigns, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT campaign, source, count(*), 0 FROM land WHERE campaign <> '' GROUP BY campaign, source ORDER BY 3 DESC, 1 LIMIT 10`},
		{&r.Countries, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT country, '', count(*), 0 FROM land GROUP BY country ORDER BY 3 DESC, 1 LIMIT 15`},
		{&r.Devices, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT device, '', count(*), 0 FROM land GROUP BY device ORDER BY 3 DESC, 1`},
		{&r.Browsers, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT browser, '', count(*), 0 FROM land GROUP BY browser ORDER BY 3 DESC, 1 LIMIT 8`},
		{&r.Systems, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT os, '', count(*), 0 FROM land GROUP BY os ORDER BY 3 DESC, 1 LIMIT 8`},
		{&r.Languages, `WITH ` + eventsCTE + `, ` + landingCTE + ` SELECT lang, '', count(*), 0 FROM land GROUP BY lang ORDER BY 3 DESC, 1 LIMIT 6`},
		{&r.Verticals, `WITH ` + eventsCTE + ` SELECT vertical, '', count(*), count(DISTINCT visitor) FROM e WHERE kind = 'event' AND name IN ('search', 'offer_view') AND vertical <> '' GROUP BY vertical ORDER BY 3 DESC, 1 LIMIT 10`},
		{&r.Categories, `WITH ` + eventsCTE + ` SELECT category, vertical, count(*), count(DISTINCT visitor) FROM e WHERE kind = 'event' AND name IN ('search', 'offer_view') AND category <> '' GROUP BY category, vertical ORDER BY 3 DESC, 1 LIMIT 12`},
		{&r.Terms, `WITH ` + eventsCTE + ` SELECT term, '', count(*), count(DISTINCT visitor) FROM e WHERE kind = 'event' AND name = 'search' AND term <> '' GROUP BY term ORDER BY 3 DESC, 1 LIMIT 15`},
		{&r.EventCounts, `WITH ` + eventsCTE + ` SELECT name, '', count(*), count(DISTINCT visitor) FROM e WHERE kind = 'event' GROUP BY name ORDER BY 3 DESC, 1`},
	}
	for _, l := range lists {
		if *l.dst, err = s.ranked(ctx, l.query, cur); err != nil {
			return nil, fmt.Errorf("report: %w", err)
		}
	}
	return r, nil
}

func (s *TrafficStore) ranked(ctx context.Context, query string, w trafficWindow) ([]traffic.Ranked, error) {
	rows, err := s.db.QueryContext(ctx, query, w.from, w.to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []traffic.Ranked{}
	for rows.Next() {
		var x traffic.Ranked
		if err := rows.Scan(&x.Label, &x.Group, &x.Count, &x.Extra); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// totals counts visitor-days, views, sessions (a visitor's events less than 30 minutes apart) and bounces (a session
// of one page and no action).
func (s *TrafficStore) totals(ctx context.Context, w trafficWindow) (traffic.Totals, error) {
	var t traffic.Totals
	var bounces int
	err := s.db.QueryRowContext(ctx, `
WITH `+eventsCTE+`,
v AS (SELECT visitor, d, bool_or(signed_in) AS signed FROM e GROUP BY visitor, d),
gaps AS (
  SELECT visitor, kind, CASE WHEN lag(occurred_at) OVER w IS NULL OR occurred_at - lag(occurred_at) OVER w > interval '30 minutes' THEN 1 ELSE 0 END AS fresh, occurred_at
  FROM e WINDOW w AS (PARTITION BY visitor ORDER BY occurred_at)
),
numbered AS (SELECT visitor, kind, sum(fresh) OVER (PARTITION BY visitor ORDER BY occurred_at) AS sid FROM gaps),
per AS (SELECT visitor, sid, count(*) FILTER (WHERE kind = 'view') AS pv, count(*) FILTER (WHERE kind = 'event') AS ev FROM numbered GROUP BY visitor, sid)
SELECT
  (SELECT count(*) FROM v),
  (SELECT count(*) FROM e WHERE kind = 'view'),
  (SELECT count(*) FROM per WHERE pv > 0),
  (SELECT count(*) FROM per WHERE pv = 1 AND ev = 0),
  (SELECT count(*) FROM e WHERE kind = 'event'),
  (SELECT count(*) FROM v WHERE signed)`, w.from, w.to).Scan(&t.Visitors, &t.Views, &t.Sessions, &bounces, &t.Events, &t.SignedIn)
	if err != nil {
		return t, err
	}
	if t.Sessions > 0 {
		t.BounceRate = float64(bounces) / float64(t.Sessions)
		t.ViewsPerSess = float64(t.Views) / float64(t.Sessions)
	}
	return t, nil
}

func (s *TrafficStore) series(ctx context.Context, w trafficWindow) ([]traffic.DayPoint, error) {
	rows, err := s.db.QueryContext(ctx, `
WITH `+eventsCTE+`, days AS (SELECT generate_series($3::date, $4::date, interval '1 day')::date AS d)
SELECT to_char(days.d, 'YYYY-MM-DD'), count(DISTINCT e.visitor), count(*) FILTER (WHERE e.kind = 'view')
FROM days LEFT JOIN e ON e.d = days.d GROUP BY days.d ORDER BY days.d`,
		w.from, w.to, w.from.In(s.zone).Format("2006-01-02"), w.to.AddDate(0, 0, -1).In(s.zone).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []traffic.DayPoint{}
	for rows.Next() {
		var p traffic.DayPoint
		if err := rows.Scan(&p.Date, &p.Visitors, &p.Views); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *TrafficStore) byHour(ctx context.Context, w trafficWindow) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `WITH `+eventsCTE+` SELECT extract(hour FROM occurred_at AT TIME ZONE 'Africa/Kinshasa')::int, count(*) FROM e WHERE kind = 'view' GROUP BY 1`, w.from, w.to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int, 24)
	for rows.Next() {
		var h, n int
		if err := rows.Scan(&h, &n); err != nil {
			return nil, err
		}
		if h >= 0 && h < 24 {
			out[h] = n
		}
	}
	return out, rows.Err()
}

// funnel counts visitor-days that saw a page, then searched, opened an offer, added to the cart or negotiated, and
// started a checkout.
func (s *TrafficStore) funnel(ctx context.Context, w trafficWindow) ([]traffic.Step, error) {
	var visited, searched, opened, chose, paid int
	err := s.db.QueryRowContext(ctx, `
WITH `+eventsCTE+`,
x AS (SELECT visitor, d, bool_or(kind = 'view') AS v, bool_or(name = 'search') AS s, bool_or(name = 'offer_view') AS o,
        bool_or(name IN ('cart_add', 'negotiate')) AS c, bool_or(name = 'checkout') AS k FROM e GROUP BY visitor, d)
SELECT count(*) FILTER (WHERE v), count(*) FILTER (WHERE v AND s), count(*) FILTER (WHERE v AND o), count(*) FILTER (WHERE v AND c), count(*) FILTER (WHERE v AND k) FROM x`,
		w.from, w.to).Scan(&visited, &searched, &opened, &chose, &paid)
	if err != nil {
		return nil, err
	}
	return []traffic.Step{{Name: "visit", Count: visited}, {Name: "search", Count: searched}, {Name: "offer_view", Count: opened}, {Name: "cart_or_negotiate", Count: chose}, {Name: "checkout", Count: paid}}, nil
}
