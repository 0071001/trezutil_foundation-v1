package conversation

import (
	"testing"
	"time"
	"unicode/utf8"
)

// Every offered date must be understood as the answer, and fit a WhatsApp row.
func TestDateOptions(t *testing.T) {
	now := time.Date(2026, 11, 30, 11, 0, 0, 0, platformZone)
	start := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		lang, param string
		start       time.Time
		count       int
		first       string
	}{
		{"fr", "start_at", time.Time{}, 8, "2026-11-30 18:00"},
		{"en", "start_at", time.Time{}, 8, "2026-11-30 18:00"},
		{"fr", "end_at", start, 7, "2026-12-01 16:00"},
	} {
		options := dateOptions(c.lang, c.param, now, c.start)
		if len(options) != c.count || options[0].Value != c.first {
			t.Fatalf("%s %s: got %d options starting %q, want %d starting %q", c.lang, c.param, len(options), options[0].Value, c.count, c.first)
		}
		for _, o := range options {
			if got, ok := resolveDateAnswer(o.Value, now, c.start); !ok || got != o.Value || !answersMissingParam(c.param, o.Value) {
				t.Errorf("%q is not read as itself: %q %v", o.Value, got, ok)
			}
			if utf8.RuneCountInString(o.Title) > 24 {
				t.Errorf("title too long: %q", o.Title)
			}
		}
	}
	late := dateOptions("fr", "start_at", time.Date(2026, 11, 30, 20, 0, 0, 0, platformZone), time.Time{})
	if len(late) != 7 || late[0].Title != "Demain" {
		t.Errorf("in the evening today is not offered, got %+v", late[0])
	}
}
