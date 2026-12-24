package traffic

import (
	"context"
	"strings"
	"time"
)

// Event is one thing recorded: a page seen, or a named action.
type Event struct {
	At       time.Time
	Visitor  string
	Kind     string // view | event
	Name     string
	Path     string
	Source   Source
	Country  string
	Device   Device
	Lang     string
	Vertical string
	Category string
	Term     string
	SignedIn bool
}

// Ranked is a label with a count of visitors (or of events) and, when it makes sense, the views behind it.
type Ranked struct {
	Label string `json:"label"`
	// Group qualifies the label: the channel of a source, the source of a campaign.
	Group string `json:"group,omitempty"`
	Count int    `json:"count"`
	Extra int    `json:"extra,omitempty"`
}

// DayPoint is one Africa/Kinshasa day of a series; a day without audience is a real zero.
type DayPoint struct {
	Date     string `json:"date"`
	Visitors int    `json:"visitors"`
	Views    int    `json:"views"`
}

// Totals are the headline figures of a window.
type Totals struct {
	// Visitors counts each person once per day and adds the days: the identifier changes daily by design, so a
	// person who comes on three days counts three times.
	Visitors     int     `json:"visitors"`
	Views        int     `json:"views"`
	Sessions     int     `json:"sessions"`
	BounceRate   float64 `json:"bounce_rate"`
	ViewsPerSess float64 `json:"views_per_session"`
	Events       int     `json:"events"`
	SignedIn     int     `json:"signed_in_visitors"`
}

// Step is one step of the funnel: how many visitor-days reached it.
type Step struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Report is everything the audience screen shows for a window of days.
type Report struct {
	From, To    string
	Days        int
	Current     Totals
	Previous    Totals
	Series      []DayPoint
	ByHour      []int // views per hour of the day (Africa/Kinshasa), 24 values
	TopPages    []Ranked
	EntryPages  []Ranked
	Channels    []Ranked
	Sources     []Ranked
	Campaigns   []Ranked
	Countries   []Ranked
	Devices     []Ranked
	Browsers    []Ranked
	Systems     []Ranked
	Languages   []Ranked
	Verticals   []Ranked
	Categories  []Ranked
	Terms       []Ranked
	EventCounts []Ranked
	Funnel      []Step
}

// Store keeps the events and answers the reports.
type Store interface {
	Insert(ctx context.Context, e Event) error
	Report(ctx context.Context, now time.Time, days int) (*Report, error)
	Purge(ctx context.Context, before time.Time) (int, error)
}

// Retention is how long raw events are kept.
const Retention = 180 * 24 * time.Hour

// Input is what the collector receives from a browser, plus what the server knows about the request.
type Input struct {
	Kind, Name, Path, Referrer     string
	UTMSource, UTMMedium, UTMName  string
	Lang, Vertical, Category, Term string
	SignedIn                       bool

	IP, UserAgent, Country, OwnHost string
	// Opt out: Do Not Track or Global Privacy Control was sent.
	OptedOut bool
}

// Collector records audience events.
type Collector struct {
	store  Store
	secret []byte
	zone   *time.Location
	now    func() time.Time
}

// NewCollector builds the collector. The secret keys the daily visitor hash and must not be empty.
func NewCollector(store Store, secret []byte) *Collector {
	zone, err := time.LoadLocation("Africa/Kinshasa")
	if err != nil {
		zone = time.FixedZone("WAT", 3600)
	}
	return &Collector{store: store, secret: secret, zone: zone, now: time.Now}
}

// WithClock replaces the clock (tests).
func (c *Collector) WithClock(now func() time.Time) *Collector { c.now = now; return c }

// Collect records one event. It returns false when the event was deliberately not kept (a robot, an opt-out, a page
// that must never be recorded, an unknown event name): that is not an error and the browser is told nothing.
func (c *Collector) Collect(ctx context.Context, in Input) (bool, error) {
	if in.OptedOut || len(c.secret) == 0 {
		return false, nil
	}
	dev := ParseUserAgent(in.UserAgent)
	if dev.Bot {
		return false, nil
	}
	path, ok := NormalizePath(in.Path)
	if !ok {
		return false, nil
	}
	e := Event{At: c.now(), Kind: in.Kind, Path: path, Device: dev, SignedIn: in.SignedIn}
	switch in.Kind {
	case "view":
		e.Source = SourceOf(in.Referrer, in.OwnHost, Campaign{Source: in.UTMSource, Medium: in.UTMMedium, Name: in.UTMName})
	case "event":
		if !EventNames[in.Name] {
			return false, nil
		}
		e.Name = in.Name
		e.Vertical = strings.ToUpper(Clean(in.Vertical, 30))
		e.Category = Clean(in.Category, 60)
		e.Term = Term(in.Term)
		e.Source = Source{Channel: ChannelInternal}
	default:
		return false, nil
	}
	if l := strings.ToLower(Clean(in.Lang, 5)); len(l) >= 2 {
		e.Lang = l[:2]
	}
	if cc := strings.ToUpper(Clean(in.Country, 2)); len(cc) == 2 && cc != "XX" && cc != "T1" {
		e.Country = cc
	}
	e.Visitor = Visitor(c.secret, e.At.In(c.zone), in.IP, in.UserAgent)
	if err := c.store.Insert(ctx, e); err != nil {
		return false, err
	}
	return true, nil
}

// Purge deletes the events older than the retention.
func (c *Collector) Purge(ctx context.Context) (int, error) {
	return c.store.Purge(ctx, c.now().Add(-Retention))
}
