package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// supplyBegan is a time that is the last day of March in UTC and the first of April where it was written.
const supplyBegan = "2030-04-01T01:30:00+02:00"

// judgeSupply reads the items as a test's record that began at a time, and judges them.
func judgeSupply(t *testing.T, j side, began string) proof.RecordVerdict {
	t.Helper()
	head := fmt.Sprintf(`{"form":1,"items":%d,"kind":"test","id":"r","commit":%q,"began":%q,"ended":"e","result":"pass","where":{"host":"local"}}`,
		len(j.good), strings.Repeat("a", 40), began)
	r, err := proof.ReadRecord("record.jsonl", []byte(head+"\n"+strings.Join(j.good, "\n")+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := proof.JudgeRecorded(j.judge, r, j.facts)
	if !ok {
		t.Fatalf("no judge %s", j.judge)
	}
	return v
}

func vitalLine(metric, factor string, p75 int, to string) string {
	return fmt.Sprintf(`{"item":"vital","metric":%q,"factor":%q,"p75":%d,"to":%q,"source":"own"}`, metric, factor, p75, to)
}

// vitalsGood is a figure at its limit for each metric and form factor, its data as old as it may be.
func vitalsGood() side {
	j := side{judge: "field-vitals", facts: proof.RecordFacts{Source: "own", DaysOld: 30}}
	for _, factor := range []string{"phone", "desktop"} {
		j.good = append(j.good, vitalLine("lcp", factor, 2500, "2030-03-01"), vitalLine("inp", factor, 200, "2030-03-31"),
			vitalLine("cls", factor, 100, "2030-03-01"))
	}
	return j
}

// goodSupply is one good side of each judge of what a run fetched.
func goodSupply() []side { return []side{vitalsGood(), dependenciesGood(nil), modulesGood()} }

// TestAJudgeOfSupplyGoodSides judges each good side, and each with one of its needed items gone.
//
// Risk: a judge that is red on a good run, or green on a run that shows nothing.
func TestAJudgeOfSupplyGoodSides(t *testing.T) {
	t.Parallel()
	for _, j := range goodSupply() {
		if v := judgeSupply(t, j, supplyBegan); v.Answer != proof.RecordNothingFound || len(v.Parts)+len(v.Own) > 0 {
			t.Errorf("%s: %+v", j.judge, v)
		}
		none := j
		none.good = []string{filler}
		if v := judgeSupply(t, none, supplyBegan); !said(v, proof.RecordNotChecked, "a needed item is missing") {
			t.Errorf("%s with none of its items: %+v", j.judge, v)
		}
	}
}

// TestTheFiguresOfAPagesSpeedAreHeldToTheirLimits changes a good side at one place each.
//
// Risk: a slow page, old data or a run that lacks a figure reads as a page that is fast.
func TestTheFiguresOfAPagesSpeedAreHeldToTheirLimits(t *testing.T) {
	t.Parallel()
	line := func(at int, with string) func(*side) { return func(j *side) { j.good[at] = with } }
	for name, c := range map[string]struct {
		with   func(*side)
		answer proof.RecordAnswer
		why    string
	}{
		"lcp over":            {line(0, vitalLine("lcp", "phone", 2501, "2030-03-31")), proof.RecordFinding, "lcp on phone: over the limit"},
		"inp over":            {line(4, vitalLine("inp", "desktop", 201, "2030-03-31")), proof.RecordFinding, "inp on desktop: over the limit"},
		"cls over":            {line(5, vitalLine("cls", "desktop", 101, "2030-03-31")), proof.RecordFinding, "cls on desktop: over the limit"},
		"a day too old":       {line(1, vitalLine("inp", "phone", 200, "2030-02-28")), proof.RecordFinding, "inp on phone: its data is older"},
		"data of the day on":  {line(1, vitalLine("inp", "phone", 200, "2030-04-01")), proof.RecordRefused, "ends after the day the run began"},
		"another source":      {func(j *side) { j.good[2] = strings.Replace(j.good[2], "own", "crux", 1) }, proof.RecordRefused, "cls on phone: not from the source"},
		"another asked for":   {func(j *side) { j.facts.Source = "crux" }, proof.RecordRefused, "not from the source"},
		"a figure left out":   {func(j *side) { j.good = j.good[1:] }, proof.RecordRefused, "lcp on phone: no figure"},
		"a figure twice":      {func(j *side) { j.good = append(j.good, j.good[3]) }, proof.RecordRefused, "lcp on desktop: a second figure"},
		"no source named":     {func(j *side) { j.facts.Source = "" }, proof.RecordRefused, "the project names no source"},
		"no days_old named":   {func(j *side) { j.facts.DaysOld = 0 }, proof.RecordRefused, "the project names no days_old"},
		"one factor, not its": {func(j *side) { j.facts.Factors, j.good = []string{"phone"}, j.good[3:] }, proof.RecordRefused, "lcp on phone: no figure"},
		"one factor, slow": {func(j *side) {
			j.facts.Factors, j.good = []string{"phone"}, j.good[:3]
			j.good[0] = vitalLine("lcp", "phone", 2501, "2030-03-31")
		}, proof.RecordFinding, "lcp on phone: over the limit"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := vitalsGood()
			c.with(&j)
			if v := judgeSupply(t, j, supplyBegan); !said(v, c.answer, c.why) {
				t.Errorf("got %+v, want %d: %s", v, c.answer, c.why)
			}
		})
	}
}

// TestAFormFactorTheProjectDoesNotNameIsNotJudged: its figure is said, and is no fault.
//
// Risk: a figure nobody asked for is red, or is passed over in silence.
func TestAFormFactorTheProjectDoesNotNameIsNotJudged(t *testing.T) {
	t.Parallel()
	j := vitalsGood()
	j.facts.Factors = []string{"phone"}
	j.good = append(j.good[:3], vitalLine("lcp", "desktop", 9000, "2020-01-01"))
	v := judgeSupply(t, j, supplyBegan)
	if v.Answer != proof.RecordNothingFound || len(v.Uncompared) != 1 || !strings.Contains(v.Uncompared[0].Why, "lcp on desktop not judged") {
		t.Errorf("got %+v, want nothing found and one figure said as not judged", v)
	}
}

// TestAnAgeIsCountedFromTheDayTheRunBeganInUTC gives one figure's day at several starts of a run.
//
// Risk: an age is a day off where the run's clock is not in UTC, or is counted from no time.
func TestAnAgeIsCountedFromTheDayTheRunBeganInUTC(t *testing.T) {
	t.Parallel()
	j := vitalsGood()
	for began, want := range map[string]proof.RecordAnswer{
		"2030-03-31T00:00:00Z":      proof.RecordNothingFound,
		"2030-03-31T23:59:59.999Z":  proof.RecordNothingFound,
		"2030-03-31T22:00:00-05:00": proof.RecordFinding,
		"2030-04-01T00:00:00Z":      proof.RecordFinding,
		"2030-03-31T01:00:00+02:00": proof.RecordRefused,
		"2030-03-31":                proof.RecordRefused,
		"yesterday":                 proof.RecordRefused,
	} {
		if v := judgeSupply(t, j, began); v.Answer != want {
			t.Errorf("%s: got %+v, want %d", began, v, want)
		}
	}
	if v := judgeSupply(t, j, "yesterday"); !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool { return strings.HasPrefix(p.Why, "began is not a time") }) {
		t.Errorf("the start that is no time is not said: %+v", v)
	}
}
