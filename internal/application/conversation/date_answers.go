package conversation

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// platformZone is the time zone "today" and "tomorrow" are counted in.
var platformZone = func() *time.Location {
	if loc, err := time.LoadLocation("Africa/Kinshasa"); err == nil {
		return loc
	}
	return time.FixedZone("WAT", 3600)
}()

// The two forms a resolved date takes; the booking reads both.
const (
	dateOnly = "2006-01-02"
	dateTime = "2006-01-02 15:04"
)

var (
	isoDateRe   = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}`) // may be followed by "T14:00"
	dayMonthRe  = regexp.MustCompile(`\b(\d{1,2})[/.](\d{1,2})(?:[/.](\d{4}|\d{2}))?\b`)
	namedDateRe = regexp.MustCompile(`\b(\d{1,2})(?:er|st|nd|rd|th)?\s+(janvier|fevrier|mars|avril|mai|juin|juillet|aout|septembre|octobre|novembre|decembre|january|february|march|april|may|june|july|august|september|october|november|december)\b(?:\s+(\d{4}))?`)
	clockRe     = regexp.MustCompile(`\b([01]?\d|2[0-3])\s*(?:heures?|h|:)\s*([0-5]\d)?(?:\b|$)`)
	amPmRe      = regexp.MustCompile(`\b(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*(am|pm)\b`)
	plainWords  = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "û", "u", "à", "a", "’", "'", "-", " ")
)

var monthNames = map[string]time.Month{
	"janvier": 1, "fevrier": 2, "mars": 3, "avril": 4, "mai": 5, "juin": 6, "juillet": 7, "aout": 8, "septembre": 9, "octobre": 10, "novembre": 11, "decembre": 12,
	"january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6, "july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12,
}

// Day words, the longer first: "après-demain" also holds "demain".
var relativeDays = []struct {
	words string
	days  int
}{
	{"apres demain", 2}, {"day after tomorrow", 2}, {"demain", 1}, {"tomorrow", 1},
	{"aujourd'hui", 0}, {"aujourdhui", 0}, {"today", 0}, {"ce soir", 0}, {"cette nuit", 0}, {"tonight", 0},
}

var weekdayNames = map[string]time.Weekday{
	"lundi": time.Monday, "mardi": time.Tuesday, "mercredi": time.Wednesday, "jeudi": time.Thursday, "vendredi": time.Friday, "samedi": time.Saturday, "dimanche": time.Sunday,
	"monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday, "thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday, "sunday": time.Sunday,
}

// resolveDateAnswer reads the date, and the time when one is given, in an answer
// to "when?": "demain", "samedi à 14h", "12/12", "3 mars", "2026-12-01 14:00".
// A weekday means the next one. fallbackDay, when set, is the day of an answer
// that gives only a time. It reports false for anything else.
func resolveDateAnswer(text string, now time.Time, fallbackDay time.Time) (string, bool) {
	s := plainWords.Replace(strings.ToLower(strings.TrimSpace(text)))
	// plainWords turned the hyphens of an ISO date into spaces: read those from the text.
	iso := isoDateRe.FindString(text)
	if iso != "" {
		s = strings.Replace(s, strings.ReplaceAll(iso, "-", " "), " ", 1)
		s = strings.TrimPrefix(strings.TrimSpace(s), "t")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	day, found := time.Time{}, false
	if iso != "" {
		parsed, err := time.Parse(dateOnly, iso)
		if err != nil {
			return "", false
		}
		day, found = parsed, true
	} else if m := namedDateRe.FindStringSubmatch(s); m != nil {
		if day, found = calendarDay(m[1], monthNames[m[2]], m[3], today); !found {
			return "", false
		}
	} else if m := dayMonthRe.FindStringSubmatch(s); m != nil {
		month, _ := strconv.Atoi(m[2])
		if day, found = calendarDay(m[1], time.Month(month), m[3], today); !found {
			return "", false
		}
	}
	padded := " " + strings.NewReplacer(",", " ", ".", " ", "!", " ", "?", " ").Replace(s) + " "
	for _, r := range relativeDays {
		if !found && strings.Contains(padded, " "+r.words+" ") {
			day, found = today.AddDate(0, 0, r.days), true
		}
	}
	if !found {
		for _, word := range strings.Fields(padded) {
			if weekday, ok := weekdayNames[word]; ok {
				ahead := (int(weekday) - int(today.Weekday()) + 7) % 7
				if ahead == 0 {
					ahead = 7
				}
				day, found = today.AddDate(0, 0, ahead), true
				break
			}
		}
	}

	hour, minute, timed := clockIn(padded)
	if !found {
		if !timed || fallbackDay.IsZero() {
			return "", false
		}
		day = fallbackDay
	}
	if !timed {
		return day.Format(dateOnly), true
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, time.UTC).Format(dateTime), true
}

// calendarDay is the given day, in the coming year when no year is written. It
// refuses a day that does not exist (31/02).
func calendarDay(dayText string, month time.Month, yearText string, today time.Time) (time.Time, bool) {
	d, err := strconv.Atoi(dayText)
	if err != nil {
		return time.Time{}, false
	}
	year := today.Year()
	if yearText != "" {
		if _, err := fmt.Sscanf(yearText, "%d", &year); err != nil {
			return time.Time{}, false
		}
		if year < 100 {
			year += 2000
		}
	}
	day := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
	if yearText == "" && day.Before(today) {
		day = time.Date(year+1, month, d, 0, 0, 0, 0, time.UTC)
	}
	return day, day.Day() == d && day.Month() == month
}

// clockIn is the time of day an answer gives, in figures or in words.
func clockIn(s string) (hour, minute int, ok bool) {
	if m := amPmRe.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		minute, _ = strconv.Atoi(m[2])
		hour %= 12
		if m[3] == "pm" {
			hour += 12
		}
		return hour, minute, true
	}
	if m := clockRe.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		minute, _ = strconv.Atoi(m[2])
		return hour, minute, true
	}
	for _, part := range []struct {
		word string
		hour int
	}{{"apres midi", 15}, {"afternoon", 15}, {"midi", 12}, {"noon", 12}, {"matin", 9}, {"morning", 9}, {"soir", 19}, {"evening", 19}, {"tonight", 19}} {
		if strings.Contains(s, " "+part.word+" ") {
			return part.hour, 0, true
		}
	}
	return 0, 0, false
}

// dateParameter is the value of a start or end date answered in a message, or
// what to tell the person when it cannot be used.
func dateParameter(name, text string, cx *domain.ConversationContext) (value, problem string) {
	var start time.Time
	if name == "end_at" && cx.PendingAction != nil {
		start, _ = bookingTime(cx.PendingAction.Parameters["start_at"])
	}
	value, ok := resolveDateAnswer(text, time.Now().In(platformZone), start)
	if !ok {
		return "", tr(cx.Language, "I didn't understand that date (try “tomorrow 2pm” or “12/12”).",
			"Je n’ai pas compris la date (écrivez par exemple « demain 14h » ou « 12/12 »).")
	}
	if end, parsed := bookingTime(value); parsed && !start.IsZero() && !end.After(start) {
		return "", tr(cx.Language, "The end has to come after the start.", "La fin doit venir après le début.")
	}
	return value, ""
}

// bookingTime reads a date this conversation stored: resolved, or written in full.
func bookingTime(value interface{}) (time.Time, bool) {
	s, _ := value.(string)
	for _, layout := range []string{dateTime, "2006-01-02T15:04", dateOnly, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
