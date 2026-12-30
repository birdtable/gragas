package proof

import (
	"slices"
	"time"
)

// oldestRun is how many days before the day of a check a run may have begun whose judge counts an age from that day.
const oldestRun = 30

// dayBegan is the day of the calendar in UTC of a record's began.
func dayBegan(began string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339, began)
	return at.UTC().Truncate(24 * time.Hour), err
}

// heldToDay holds the day a run began to the day of the check, for the judges that count an age from it: what the run
// says of an age is worth no more than its own clock. It answers true with the verdict where no judge is to be asked.
// A began that is no time is left to the judge, which refuses it.
func (ask RecordedAsk) heldToDay(r *Record) (RecordVerdict, bool) {
	if ask.Example || !slices.Contains([]string{"dependency-health", "field-vitals", "old-way-blocked"}, ask.Judge) {
		return RecordVerdict{}, false
	}
	began, err := dayBegan(r.Began)
	if err != nil {
		return RecordVerdict{}, false
	}
	today, err := time.Parse(time.DateOnly, ask.Today)
	switch days := daysFrom(began, today); {
	case err != nil:
		return only(RecordNotChecked, "this check was given no day, so nobody can say how old the run is"), true
	case days < 0:
		return only(RecordRefused, "the run began after the day of this check"), true
	case days > oldestRun:
		return only(RecordNotChecked, "the run is older than 30 days, run it again"), true
	}
	return RecordVerdict{}, false
}

// besideDay says the day the run began beside the verdict of a judge that reads it. An example has no day but its own.
func (ask RecordedAsk) besideDay(r *Record, v RecordVerdict) RecordVerdict {
	began, err := dayBegan(r.Began)
	if ask.Example || err != nil || !slices.Contains([]string{"dependency-health", "field-vitals", "module-lag", "old-way-blocked"}, ask.Judge) {
		return v
	}
	v.Uncompared = append(v.Uncompared, RecordPart{Why: "the run began", Labels: labelled("on", began.Format(time.DateOnly))})
	return v
}
