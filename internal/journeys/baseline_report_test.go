package journeys

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	// linterReport is the file the project's own linter run wrote, in the form
	// the stand-in reads: path:line:key:message.
	linterReport = "report.txt"
	// findingsRecord is where baseline keeps the counts.
	findingsRecord = ".gragas/baseline.jsonl"
)

// readsReports is judgedByStandin with a plugin that reads a report too.
func readsReports(t *testing.T, s builtSource) {
	t.Helper()
	judgedProviding(t, s, `"entries", "build", "compare", "report"`)
}

// recordedFindings is each count the record of the project in dir holds, as
// its rule, its file and its number.
func recordedFindings(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for line := range strings.Lines(read(t, dir, findingsRecord)) {
		var row struct {
			Kind, Rule, File string
			Count            int
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("read a line of the record: %v\n%s", err, line)
		}
		if row.Kind == "findings" {
			out = append(out, fmt.Sprintf("%s %s %d", row.Rule, row.File, row.Count))
		}
	}
	return out
}

// reportedProject is a project on a release whose plugin reads a report.
type reportedProject struct {
	dir string
	env map[string]string
}

// baseline runs gragas baseline with flags over a report of findings, and
// wants it to end code and to say each of says. A run that is not told to
// apply, or that ends otherwise than done, leaves every file as it was, the
// record among them.
func (p reportedProject) baseline(t *testing.T, findings, flags []string, code int, says ...string) ([]string, result) {
	t.Helper()
	write(t, p.dir, linterReport, strings.Join(findings, "\n")+"\n")
	before := filesBelow(t, p.dir)
	args := append([]string{"baseline", linterReport, "--tool", "golangci-lint"}, flags...)
	r := run(t, p.dir, p.env, args...)
	ends(t, strings.Join(args, " "), r, code, says...)
	if (code != 0 || !slices.Contains(flags, "--apply")) && !maps.Equal(filesBelow(t, p.dir), before) {
		t.Fatalf("%q changed the project's files", args)
	}
	return args, r
}

// refused wants baseline to refuse the report with flags and a yes, naming
// grown, the row that has more than the record lets in.
func (p reportedProject) refused(t *testing.T, findings, flags []string, grown string) {
	t.Helper()
	p.baseline(t, findings, append(slices.Clone(flags), "--apply"), 5, "more findings than recorded, so nothing is written", grown)
}

// holds fails the test unless the record holds want and no other count.
func (p reportedProject) holds(t *testing.T, after string, want ...string) {
	t.Helper()
	if got := recordedFindings(t, p.dir); !slices.Equal(got, want) {
		t.Fatalf("%s the record holds %q, want %q", after, got, want)
	}
}

// wayOut are the flags a rule counted for the first time needs. The day is far
// off, so that no run of a journey finds the findings due.
func wayOut() []string {
	return []string{"--findings-owner", "ana", "--ticket", "https://example.test/t/1", "--zero-by", "2099-12-31"}
}

// TestAReportsFindingsAreRecordedAndOnlyAFlagLetsMoreIn: the built binary in a
// project on a release whose golangci-lint plugin reads a report. The plan
// writes nothing and --apply records. One finding more ends 1 under --check
// and is refused without it, whatever flag is given. --new-rules lets in a
// rule counted for the first time, and no more of a rule the record holds;
// --moved lets in the findings of a file that is gone, and no more than it
// had. Fewer findings make the record smaller, and what was fixed is then
// new. It approves a plugin, so it runs on a CI runner alone. Risk: new
// findings recorded as old ones by a flag that lets in more than it says.
func TestAReportsFindingsAreRecordedAndOnlyAFlagLetsMoreIn(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, secondLinted, readsReports)
	env["COLUMNS"] = "80"
	commitAll(t, dir, env)
	p := reportedProject{dir, env}
	shown := func(name string, findings, flags []string, code int, says ...string) {
		t.Helper()
		args, r := p.baseline(t, findings, flags, code, says...)
		goldenShown(t, name, runMasked(releaseShown(args, r, p.dir)))
	}

	const (
		a1    = "internal/a.go:3:errorlint:no step is named"
		a2    = "internal/a.go:9:errorlint:no step is named"
		a3    = "internal/a.go:12:errorlint:no step is named"
		b1    = "internal/b.go:4:errorlint:no step is named"
		cNew  = "internal/c.go:2:nilerr:no cause is named"
		cOld  = "internal/c.go:8:errorlint:no step is named"
		d1    = "internal/d.go:4:errorlint:no step is named"
		d2    = "internal/d.go:6:errorlint:no step is named"
		dNew  = "internal/d.go:9:nilerr:no cause is named"
		other = "internal/b.go:7:unstated:a rule of the tool alone"

		inA, inB, inC, inD = "base.errors.1 internal/a.go 2", "base.errors.1 internal/b.go 1", "base.errors.2 internal/c.go 1", "base.errors.1 internal/d.go 1"
	)
	apply, check, newRules, moved := []string{"--apply"}, []string{"--check"}, []string{"--new-rules"}, []string{"--moved"}

	old := []string{a1, a2, b1}
	shown("baseline-plan-80", append(slices.Clone(old), other), wayOut(), 6, "3 findings of 1 rule in 2 files", "not counted, no rule states them", "unstated")
	shown("baseline-apply-80", old, append(wayOut(), "--apply"), 0, "recorded 3 findings of 1 rule in 2 files")
	p.holds(t, "after --apply", inA, inB)
	p.baseline(t, old, check, 0, "no more findings than recorded")

	const grownA = "base.errors.1 in internal/a.go: 2 recorded, 3 now"
	more := []string{a1, a2, a3, b1}
	shown("baseline-check-more-80", more, check, 1, grownA)
	p.refused(t, more, nil, grownA)
	p.refused(t, more, newRules, grownA)
	p.refused(t, more, moved, grownA)

	const newC = "base.errors.2 in internal/c.go: 0 recorded, 1 now"
	first := []string{a1, a2, b1, cNew}
	p.refused(t, first, nil, newC)
	p.refused(t, first, moved, newC)
	p.refused(t, []string{a1, a2, a3, b1, cNew}, newRules, grownA)
	p.refused(t, []string{a1, a2, b1, cNew, cOld}, newRules, "base.errors.1 in internal/c.go: 0 recorded, 1 now")
	p.holds(t, "before --new-rules is applied", inA, inB)
	shown("baseline-new-rules-80", first, append(wayOut(), "--new-rules"), 6, "added to the record: 1 rule", "base.errors.2: 1 finding added")
	p.baseline(t, first, append(wayOut(), "--new-rules", "--apply"), 0, "recorded 4 findings of 2 rules in 3 files")
	p.holds(t, "after --new-rules", inA, inB, inC)
	p.refused(t, append(slices.Clone(first), dNew), newRules, "base.errors.2 in internal/d.go: 0 recorded, 1 now")

	// b.go is d.go from here on
	gone := []string{a1, a2, cNew, d1}
	const movedD = "base.errors.1 in internal/d.go: 0 recorded, 1 now"
	p.refused(t, gone, nil, movedD)
	p.refused(t, gone, newRules, movedD)
	p.refused(t, append(slices.Clone(first), d1), moved, movedD)
	p.refused(t, []string{a1, a2, cNew, d1, d2}, moved, "base.errors.1 in internal/d.go: 0 recorded, 2 now")
	p.refused(t, []string{a1, a2, a3, cNew, d1}, moved, grownA)
	p.holds(t, "before --moved is applied", inA, inB, inC)
	shown("baseline-moved-80", gone, moved, 6, "no longer in the file recorded: 1 finding", "added to the record: 1 rule", "base.errors.1: 1 finding added")
	p.baseline(t, gone, []string{"--moved", "--apply"}, 0, "recorded 4 findings of 2 rules in 3 files")
	p.holds(t, "after --moved", inA, inD, inC)

	fixed := []string{a1, cNew, d1}
	p.baseline(t, fixed, check, 1, "1 finding fewer than recorded")
	p.baseline(t, fixed, apply, 0, "recorded 3 findings of 2 rules in 3 files")
	p.holds(t, "after a finding was fixed", "base.errors.1 internal/a.go 1", inD, inC)
	p.baseline(t, gone, check, 1, "base.errors.1 in internal/a.go: 1 recorded, 2 now")
}
