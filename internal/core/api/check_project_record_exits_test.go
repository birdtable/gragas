package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestACountOfOldFindingsEnds: a counted rule with no owner, ticket and end, one
// whose day or stage has come and an end put off since the merge base are
// findings of the rule that binds the baselines key, and of none without one.
// Risk: old findings are recorded once and stay for good.
func TestACountOfOldFindingsEnds(t *testing.T) {
	t.Parallel()
	const count = `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n" +
		`{"count":3,"file":"a.go","format":1,"kind":"findings","rule":"go.errors.9","tool":"standin"}` + "\n"
	exit := func(owner, zeroBy string) string {
		return `{"format":2,"kind":"findings-exit","owner":"` + owner + `","rule":"go.errors.9","ticket":"acme/app#1","tool":"standin","zero_by":"` + zeroBy + `"}` + "\n"
	}
	stages := func(now string, names ...string) string {
		return `{"format":2,"kind":"stages","names":["` + strings.Join(names, `","`) + `"],"now":"` + now + `"}` + "\n"
	}
	// today is 2026-11-22
	tomorrow := count + exit("ana", "2026-11-23")
	build := count + exit("ana", "v1") + stages("build", "build", "v1")
	for name, c := range map[string]struct {
		record, base, says string
		listed             bool
	}{
		"a day to come":           {record: tomorrow, base: tomorrow},
		"an old record":           {record: count, base: count, says: `add to .gragas/baseline.jsonl the line {"format":2,"kind":"findings-exit"`},
		"the exit taken out":      {record: count, base: tomorrow, says: "says no owner, ticket and end"},
		"due today":               {record: count + exit("ana", "2026-11-22"), base: count + exit("ana", "2026-11-22"), says: "which has come"},
		"a stage to come":         {record: build, base: build},
		"the stage reached":       {record: count + exit("ana", "v1") + stages("v1", "build", "v1"), base: build, says: "at or past"},
		"no such stage":           {record: count + exit("ana", "v2") + stages("build", "build", "v1"), base: "", says: "an end that is none"},
		"an earlier day":          {record: tomorrow, base: count + exit("ana", "2027-01-01")},
		"a later day":             {record: count + exit("ana", "2027-01-01"), base: tomorrow, says: "where the merge base said 2026-11-23"},
		"a later stage":           {record: count + exit("ana", "v2") + stages("build", "build", "v1", "v2"), base: build, says: "where the merge base said v1"},
		"a day for a stage":       {record: tomorrow + stages("build", "build", "v1"), base: build, says: "where the merge base said v1"},
		"the stage set back":      {record: build, base: count + exit("ana", "v1") + stages("v1", "build", "v1"), says: "before v1 of the merge base"},
		"a stage taken out":       {record: count + exit("ana", "v1") + stages("v1", "v1"), base: build, says: "no longer has the stage build"},
		"a stage put in":          {record: count + exit("ana", "v1") + stages("build", "build", "beta", "v1"), base: build},
		"another owner is listed": {record: count + exit("bo", "2026-11-23"), base: tomorrow, says: "is owned by bo", listed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := map[string]string{weakerFile: c.base}
			got := weakerChecked(t, map[string]string{weakerFile: c.record}, base, bindsBaselines(t, "must"), []plugin.CompareLine{}...)
			var said []model.GateFinding
			for _, f := range got.Findings {
				if f.File == weakerFile {
					said = append(said, f)
				}
			}
			if c.says == "" {
				if len(said) > 0 {
					t.Fatalf("want no finding of the record, got %+v", said)
				}
				return
			}
			at := slices.IndexFunc(said, func(f model.GateFinding) bool { return strings.Contains(f.Msg+" "+f.Fix, c.says) })
			if at < 0 {
				t.Fatalf("no finding saying %q: %+v rows %+v", c.says, got.Findings, got.NotChecked)
			}
			if f := said[at]; f.Advisory != c.listed || !c.listed && (f.Rule != "go.ratchets.4" || !f.New) {
				t.Errorf("the finding %+v: listed %v wanted", f, c.listed)
			}
		})
	}
	t.Run("no rule binds the key", func(t *testing.T) {
		t.Parallel()
		got := weakerChecked(t, map[string]string{weakerFile: count}, map[string]string{weakerFile: count}, boundStandin(t), []plugin.CompareLine{}...)
		if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.File == weakerFile }) {
			t.Errorf("a finding of the record with no rule for it: %+v", got.Findings)
		}
	})
}
