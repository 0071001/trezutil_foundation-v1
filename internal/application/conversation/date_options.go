package conversation

import (
	"fmt"
	"time"
)

// DateOptionsKey is the response metadata holding the dates a channel can offer
// when the assistant asks "when?".
const DateOptionsKey = "date_options"

// DateOption is one date a person can pick instead of typing it.
type DateOption struct {
	Title  string // "Demain", "Samedi 05/12"
	Detail string // the date and time it stands for
	Value  string // what picking it answers, read like a typed date
}

var weekdaysFR = [...]string{"Dimanche", "Lundi", "Mardi", "Mercredi", "Jeudi", "Vendredi", "Samedi"}

// dateOptions offers the coming days for a start, or the usual lengths after
// start for an end. The hours are those the web date picker proposes.
func dateOptions(lang, param string, now time.Time, start time.Time) []DateOption {
	fr := isFrench(lang)
	dayName := func(t time.Time) string {
		if fr {
			return weekdaysFR[t.Weekday()]
		}
		return t.Weekday().String()
	}
	option := func(title string, t time.Time) DateOption {
		return DateOption{Title: title, Detail: fmt.Sprintf("%s %s", dayName(t), t.Format("02/01 15:04")), Value: t.Format(dateTime)}
	}
	at := func(day time.Time, hour int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, time.UTC)
	}

	if param == "end_at" && !start.IsZero() {
		options := []DateOption{option(tr(lang, "2 hours later", "2 heures après"), start.Add(2*time.Hour))}
		for _, nights := range []int{1, 2, 3, 4, 5, 7} {
			title := fmt.Sprintf(tr(lang, "%d nights", "%d nuits"), nights)
			if nights == 1 {
				title = tr(lang, "1 night", "1 nuit")
			}
			options = append(options, option(title, at(start.AddDate(0, 0, nights), 11)))
		}
		return options
	}

	var options []DateOption
	if now.Hour() < 17 {
		options = append(options, option(tr(lang, "Today", "Aujourd’hui"), at(now, 18)))
	}
	for ahead := 1; ahead <= 7; ahead++ {
		day := at(now.AddDate(0, 0, ahead), 14)
		title := fmt.Sprintf("%s %s", dayName(day), day.Format("02/01"))
		if ahead == 1 {
			title = tr(lang, "Tomorrow", "Demain")
		}
		options = append(options, option(title, day))
	}
	return options
}
