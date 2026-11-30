package conversation

import (
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestResolveDateAnswer(t *testing.T) {
	// A Monday.
	now := time.Date(2026, 11, 30, 11, 0, 0, 0, platformZone)
	cases := map[string]string{
		"Demain":              "2026-12-01",
		"demain à 14h":        "2026-12-01 14:00",
		"Demain 9h30":         "2026-12-01 09:30",
		"après-demain":        "2026-12-02",
		"aujourd’hui à 18:00": "2026-11-30 18:00",
		"ce soir":             "2026-11-30 19:00",
		"samedi":              "2026-12-05",
		"lundi matin":         "2026-12-07 09:00",
		"samedi après-midi":   "2026-12-05 15:00",
		"tomorrow at 2pm":     "2026-12-01 14:00",
		"12/12":               "2026-12-12",
		"le 03/01":            "2027-01-03",
		"12/12/2026 à 10h":    "2026-12-12 10:00",
		"3 mars":              "2027-03-03",
		"1er décembre":        "2026-12-01",
		"2026-12-01":          "2026-12-01",
		"2026-12-01 14:00":    "2026-12-01 14:00",
		"2026-12-01T14:00":    "2026-12-01 14:00",
	}
	for text, want := range cases {
		if got, ok := resolveDateAnswer(text, now, time.Time{}); !ok || got != want {
			t.Errorf("%q: got %q %v, want %q", text, got, ok, want)
		}
		if !answersMissingParam("start_at", text) {
			t.Errorf("%q must be read as an answer to the date question", text)
		}
	}
	for _, text := range []string{"ce week-end", "la semaine prochaine", "31/02", "2026-13-40", "14h"} {
		if got, ok := resolveDateAnswer(text, now, time.Time{}); ok {
			t.Errorf("%q: got %q, want no date", text, got)
		}
	}
	// A time alone ends on the day the booking starts.
	if got, ok := resolveDateAnswer("17h", now, time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)); !ok || got != "2026-12-01 17:00" {
		t.Errorf("time only: got %q %v", got, ok)
	}
}

func TestDateParameter(t *testing.T) {
	cx := &domain.ConversationContext{Language: "fr", PendingAction: &domain.CommerceAction{Parameters: map[string]interface{}{"start_at": "2030-01-10"}}}
	if value, problem := dateParameter("end_at", "12/01/2030", cx); problem != "" || value != "2030-01-12" {
		t.Errorf("end after start: got %q, problem %q", value, problem)
	}
	for _, text := range []string{"10/01/2030", "09/01/2030", "plus tard"} {
		if value, problem := dateParameter("end_at", text, cx); problem == "" {
			t.Errorf("%q: got %q, want the question asked again", text, value)
		}
	}
}
