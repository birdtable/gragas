package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnOldCountOnlyGoesDown: check holds the counts of the record to those at
// the merge base, so a count raised by hand, a tool taken out and a count for a
// new file while none has gone fail.
// Risk: a change writes its own finding into the record and passes.
func TestAnOldCountOnlyGoesDown(t *testing.T) {
	t.Parallel()
	const raised, unnamed = "where the merge base counted", "no longer says the old findings"
	const tool = `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n"
	row := func(rule, file, count string) string {
		return `{"count":` + count + `,"file":"` + file + `","format":1,"kind":"findings","rule":"` + rule + `","tool":"standin"}` + "\n"
	}
	base := tool + row("go.errors.9", "a.go", "3")
	for name, c := range map[string]struct {
		record, base, says string
	}{
		"as at the base":                {record: base, base: base},
		"a smaller count":               {record: tool + row("go.errors.9", "a.go", "2"), base: base},
		"no count left":                 {record: tool, base: base},
		"a rule counted the first time": {record: base + row("go.errors.8", "a.go", "1"), base: base},
		"a moved file":                  {record: tool + row("go.errors.9", "b.go", "3"), base: base},
		"a tool the base does not name": {record: base, base: ""},
		"two files hold what one did":   {record: tool + row("go.errors.9", "b.go", "2") + row("go.errors.9", "c.go", "1"), base: base},
		"a moved file with more":        {record: tool + row("go.errors.9", "b.go", "4"), base: base, says: raised},
		"two new files, over together":  {record: tool + row("go.errors.9", "b.go", "2") + row("go.errors.9", "c.go", "2"), base: base, says: raised},
		"a raised count":                {record: tool + row("go.errors.9", "a.go", "4"), base: base, says: raised},
		"a new file, none gone":         {record: base + row("go.errors.9", "b.go", "1"), base: base, says: raised},
		"a first count where none was":  {record: tool + row("go.errors.9", "a.go", "1"), base: tool, says: ""},
		"a tool taken out":              {record: otherTool, base: base, says: unnamed},
		"a tool with no count taken":    {record: otherTool, base: tool, says: unnamed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := weakerChecked(t, map[string]string{weakerFile: c.record}, map[string]string{weakerFile: c.base}, boundStandin(t), []plugin.CompareLine{}...)
			for _, says := range []string{raised, unnamed} {
				at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, says) })
				if (at >= 0) != (c.says == says) {
					t.Errorf("a finding saying %q: %v, want %v: %+v rows %+v", says, at >= 0, c.says == says, got.Findings, got.NotChecked)
				} else if at >= 0 && (got.Findings[at].Advisory || got.Findings[at].Rule != "" || !got.Findings[at].New) {
					t.Errorf("the finding %+v: want it failing, of no rule", got.Findings[at])
				}
			}
		})
	}
}

// TestTheRecordIsReadWhereTheCheckEndsEarly: a release that cannot be held ends
// the check of the placed files, and the record is read all the same.
// Risk: a broken line of the record, or a raised count, is passed in silence.
func TestTheRecordIsReadWhereTheCheckEndsEarly(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{own: "d on\n", unshipped: true, files: map[string]string{weakerFile: "x\n"}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(rowsWith(got, "were not held to release")) == 0 {
		t.Fatalf("the check did not end early: %+v", got.NotChecked)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is taken as recorded") }) {
		t.Errorf("no finding of the broken record: %+v rows %+v", got.Findings, got.NotChecked)
	}
}
