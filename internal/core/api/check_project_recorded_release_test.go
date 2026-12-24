package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestWhatAReleaseTookFromARuleIsNotCompared checks rows that ask less than at the merge base since the release reads
// less. Risk: a project is red for a row it had to change, or it takes a run out by its own hand and nobody sees it.
func TestWhatAReleaseTookFromARuleIsNotCompared(t *testing.T) {
	t.Parallel()
	const (
		noRun  = "the recorded run of go.errors.1 is no longer asked: no recorded run shows that rule in this release"
		noName = "recorded.floors of go.errors.1 is no longer asked: the rule does not read it in this release"
	)
	layout := rule("go.errors.1", "active", "gragas", "layout")
	judge := func(name string) string { return recordedRow("go.errors.1", "active", "value: "+name+", ") }
	row := func(asks *model.HeldRecorded) []model.HeldCheck {
		return []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}, Recorded: asks}}
	}
	base := func(asks string) string {
		return `{"checks":[{"command":"shelf prove","recorded":` + asks + `,"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	}
	const floors = `{"floors":{"postgres":160000}}`
	waive := []model.Waiver{{ID: "w1", Rule: "go.errors.1", Path: checksPath, Expiry: "2027-01-01", State: model.WaiverActive}}
	bare := &model.HeldRecorded{}
	for name, c := range map[string]struct {
		book, base string
		now        *model.HeldRecorded
		release    bool
		waivers    []model.Waiver
		red        bool
		said       string
	}{
		"no run shows the rule":                             {layout, base("{}"), nil, true, nil, false, noRun},
		"no run shows the rule, by a folder of the project": {layout, base("{}"), nil, false, nil, true, "recorded is gone"},
		"no run shows the rule, by a folder, with a waiver": {layout, base("{}"), nil, false, waive, false, "a waiver stands for it"},
		"the binding is switched off in the release":        {strings.Replace(judge("compare-write"), "severity: error", "severity: \"off\", reason: not here", 1), base("{}"), nil, true, nil, false, noRun},
		"the judge is not known":                            {judge("of-another-day"), base("{}"), nil, true, nil, true, "recorded is gone"},
		"a run still shows the rule":                        {judge("compare-write"), base("{}"), nil, true, nil, true, "recorded is gone"},
		"a name is not read":                                {judge("compare-write"), base(floors), bare, true, nil, false, noName},
		"a name is not read, by a folder of the project":    {judge("compare-write"), base(floors), bare, false, nil, true, `recorded.floors: \"postgres\" is gone`},
		"a name is not read, by a folder, with a waiver":    {judge("compare-write"), base(floors), bare, false, waive, false, "a waiver stands for it"},
		"a name is not read, and the run is not asked for":  {judge("compare-write"), base(floors), nil, true, nil, true, "recorded is gone"},
		"a name is still read":                              {judge("store-port"), base(floors), bare, true, nil, true, `recorded.floors: \"postgres\" is gone`},
		"a name of a judge that is not known":               {judge("of-another-day"), base(floors), bare, true, nil, true, `recorded.floors: \"postgres\" is gone`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkedFromBase(t, c.book, c.base, row(c.now), c.waivers, c.release)
			if red := len(ofKind(got, model.GateRecordedAskWeakened)) > 0; red != c.red {
				t.Errorf("red is %v, want %v: %+v", red, c.red, got.Findings)
			}
			if said := everyWord(t, got); !strings.Contains(said, c.said) || c.red && strings.Contains(said, "no longer asked: ") && c.now == bare {
				t.Errorf("%q is not said: %s", c.said, said)
			}
		})
	}
}

// TestARowTheReleaseReadsNoMoreSaysWhatMendsIt checks a row kept as it was. Risk: the way out that is named is red too.
func TestARowTheReleaseReadsNoMoreSaysWhatMendsIt(t *testing.T) {
	t.Parallel()
	const waiver = "write a waiver for the rule with the path"
	asks := func(r model.HeldRecorded) []model.HeldCheck {
		return []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}, Recorded: &r}}
	}
	base := `{"checks":[{"command":"shelf prove","rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	for name, c := range map[string]struct {
		book string
		row  model.HeldRecorded
		said string
		// both is whether the waiver is named under a release too.
		both bool
	}{
		"no run shows the rule": {rule("go.errors.1", "active", "gragas", "layout"), model.HeldRecorded{}, "take recorded out of its row in", false},
		"a name is not read": {
			recordedRow("go.errors.1", "active", "value: compare-write, "), model.HeldRecorded{Floors: map[string]int64{"postgres": 160000}},
			"recorded.floors is not read for this rule: take it out of its row in", false,
		},
		"a name is not read by the rule that took another's place": {
			recordedRow("go.errors.1", "active", "value: compare-write, ") + rule("go.errors.2", "retired", "gragas", "record-store-mutation-1"),
			model.HeldRecorded{Floors: map[string]int64{"postgres": 160000}},
			"recorded.floors is not read for this rule: take it out of its row in", true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, release := range []bool{true, false} {
				got := ofKind(checkedFromBase(t, c.book, base, asks(c.row), nil, release), model.GateRecordedRunRefused)
				if len(got) != 1 || !strings.Contains(got[0].Msg, c.said) || strings.Contains(got[0].Msg, waiver) != (c.both || !release) {
					t.Errorf("a release is %v: %+v, want one that says %q, and the waiver for a folder or a rule that took another's place", release, got, c.said)
				}
			}
		})
	}
}

// TestOnlyThePinnedReleaseTakesFromARule checks a row that asks less under pins that name no release, or not the one
// that was read. Risk: a rulebook the project can write takes a run out of a rule and the check stays green.
func TestOnlyThePinnedReleaseTakesFromARule(t *testing.T) {
	t.Parallel()
	const base = `{"checks":[{"command":"shelf prove","recorded":{},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	now := []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}}}
	for name, c := range map[string]struct {
		set func(pin *model.Pin, held string)
		red int
	}{
		"the release the pin names": {func(pin *model.Pin, held string) { pin.Version, pin.ContentHash = "1.0.0", held }, 0},
		"a hash and no version":     {func(pin *model.Pin, held string) { pin.ContentHash = held }, 1},
		"a version and no hash":     {func(pin *model.Pin, _ string) { pin.Version = "1.0.0" }, 1},
		"the hash of other bytes": {func(pin *model.Pin, _ string) {
			pin.Version, pin.ContentHash = "1.0.0", "t2:"+strings.Repeat("0", 64)
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkedFromPin(t, rule("go.errors.1", "active", "gragas", "layout"), base, now, nil, c.set)
			if red := ofKind(got, model.GateRecordedAskWeakened); len(red) != c.red {
				t.Errorf("%d findings, want %d: %+v", len(red), c.red, got.Findings)
			}
		})
	}
}

// TestEachNameAReleaseNoLongerReadsIsALine takes each name out of a row. Risk: one of them alone stays asked for.
func TestEachNameAReleaseNoLongerReadsIsALine(t *testing.T) {
	t.Parallel()
	now := []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}, Recorded: &model.HeldRecorded{}}}
	// a schema row holds its migrations and each of its queries together
	queries := make([]string, 0, len(model.SchemaQueries()))
	for _, q := range slices.Sorted(slices.Values(model.SchemaQueries())) {
		queries = append(queries, `"`+q+`":"db/`+q+`.sql"`)
	}
	schema := `"migrations":["db/1.sql"],"queries":{` + strings.Join(queries, ",") + `}`
	for name, asks := range map[string]string{
		"design": `"design":"docs/design.md"`, "floors": `"floors":{"postgres":160000}`, "migrations": schema,
		"minimums": `"minimums":{"orders":1}`, "queries": schema, "workload": `"workload":"db/load.json"`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := `{"checks":[{"command":"shelf prove","recorded":{` + asks + `},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
			got := checkedFromBase(t, recordedRow("go.errors.1", "active", "value: compare-write, "), base, now, nil, true)
			if red := ofKind(got, model.GateRecordedAskWeakened); len(red) != 0 {
				t.Errorf("a name the release does not read is a finding: %+v", red)
			}
			if said := everyWord(t, got); !strings.Contains(said, "recorded."+name+" of go.errors.1 is no longer asked") {
				t.Errorf("the name is not said: %s", said)
			}
		})
	}
}
