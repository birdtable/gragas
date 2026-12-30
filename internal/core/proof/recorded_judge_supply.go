package proof

import (
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// supplyJudges is the judges of what a run fetched of a project from outside it.
func supplyJudges() []RecordedJudge {
	return []RecordedJudge{
		{"dependency-health", []string{"manifest", "dependency"}, judgeDependencyHealth},
		{"field-vitals", []string{"vital"}, judgeFieldVitals},
		{"module-lag", []string{"module"}, judgeModuleLag},
	}
}

// began is the day of the calendar in UTC on which the run began, which an age is counted from.
func (b *bench) began() (time.Time, bool) {
	at, err := dayBegan(b.record.Began)
	if err != nil {
		b.say(RecordPart{Answer: RecordRefused, Why: "began is not a time, so no age can be counted from it", Line: 1})
		return time.Time{}, false
	}
	return at, true
}

// dayOf is the day a key of an item holds, and false where it has none.
func dayOf(it RecordItem, key string) (time.Time, bool) {
	day, err := time.Parse(time.DateOnly, it.Values.Text(key))
	return day, err == nil
}

// daysFrom is how many days lie from one day to a later one, below 0 where it is not later.
func daysFrom(day, later time.Time) int64 { return (later.Unix() - day.Unix()) / (24 * 60 * 60) }

// vitalMetrics is the metrics of a page's speed.
func vitalMetrics() []string { return []string{"lcp", "inp", "cls"} }

// vitalLimit is the most a good page has of a metric, as a record writes it.
func vitalLimit(metric string) int64 {
	switch metric {
	case "lcp":
		return 2500
	case "inp":
		return 200
	}
	return 100
}

// judgeFieldVitals holds each figure of the speed a page's visitors had to its limit, and its data to the age the
// project allows.
func judgeFieldVitals(b *bench) {
	source, oldest, factors := b.facts.Source, b.facts.DaysOld, b.facts.Factors
	if source == "" {
		b.say(RecordPart{Answer: RecordRefused, Why: "the project names no source", Item: "vital"})
	}
	if oldest < 1 {
		b.say(RecordPart{Answer: RecordRefused, Why: "the project names no days_old", Item: "vital"})
	}
	if len(factors) == 0 {
		factors = model.RecordedFactors()
	}
	items := b.each("vital")
	if len(items) == 0 {
		b.missing("vital", nil, "")
		return
	}
	today, dated := b.began()
	seen := map[string]bool{}
	for _, it := range items {
		metric, factor := it.Values.Text("metric"), it.Values.Text("factor")
		which := metric + " on " + factor
		if !slices.Contains(factors, factor) {
			b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
				Why: which + " not judged: the project does not name the form factor", Item: it.Name, Line: it.Line,
			})
			continue
		}
		b.ran(!seen[which], it, nil, which+": a second figure")
		seen[which] = true
		b.ran(source == "" || it.Values.Text("source") == source, it, nil, which+": not from the source the project names")
		if to, ok := dayOf(it, "to"); ok && dated {
			age := daysFrom(to, today)
			b.ran(age >= 0, it, nil, which+": its data ends after the day the run began")
			b.finds(oldest >= 1 && age > oldest, it, nil, which+": its data is older than the project allows, in days", age)
		}
		p75 := whole(it, "p75")
		b.finds(p75 > vitalLimit(metric), it, nil, which+": over the limit of a good page", p75)
	}
	for _, factor := range factors {
		for _, metric := range vitalMetrics() {
			if which := metric + " on " + factor; !seen[which] {
				b.say(RecordPart{Answer: RecordRefused, Why: which + ": no figure", Item: "vital"})
			}
		}
	}
}
