package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// baselineArgs is a whole new baseline of go.errors.1, the fixture book's
// must rule, counting count of the linter's findings, with any more flags.
func baselineArgs(count string, more ...string) []string {
	return append([]string{"baseline", "legacy-errors", "--rule", "go.errors.1", "--tool", "linter", "--count", count,
		"--baseline-owner", "team-a", "--zero-by", "2099-12-31", "--ticket", "acme/api#12"}, more...)
}

// TestABaselineIsRecordedThenOnlyShrinks: the built binary in a project that
// pins the fixture book. baseline without --apply shows the plan and writes
// nothing; a field that cannot be a baseline and a rule the book does not
// hold are each refused and write nothing; --apply records the baseline at
// 12, counted by the command today, and the same baseline again has nothing
// to do. A count of 13 is refused naming the growth and leaves the file byte
// for byte; a count of 9 lowers it, and 0 closes it with the record kept. A
// baseline into a file laid out by hand is refused and writes nothing. The
// plan is shown at 80 columns, today's date as <today>.
// Risk: a baseline written by a dry run, a count raised to hide new findings
// (gates.ratchets.1), a second run that writes, or a file laid out by hand
// rewritten.
func TestABaselineIsRecordedThenOnlyShrinks(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	file := filepath.Join(dir, ".gragas", "baselines.json")
	unwritten := func(what string) {
		t.Helper()
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("%s wrote the baselines file (%v)", what, err)
		}
	}
	args := baselineArgs("12")
	plan := run(t, dir, env, args...)
	ends(t, "baseline without --apply", plan, 6, "baseline legacy-errors: go.errors.1 counted for linter at 12", "the count may only shrink", ".gragas/baselines.json")
	unwritten("a dry run")
	goldenShown(t, "baseline-plan-80", createdOn.ReplaceAllString(scrub(transcript(args, plan), dir), "<today>"))

	for _, tc := range []struct {
		what string
		args []string
		code int
		says string
	}{
		{"no --baseline-owner", []string{"baseline", "legacy-errors", "--rule", "go.errors.1", "--tool", "linter", "--count", "3", "--zero-by", "2099-12-31", "--apply"}, 2, "--baseline-owner"},
		{"an id not a slug", []string{"baseline", "Legacy", "--rule", "go.errors.1", "--tool", "linter", "--count", "3", "--baseline-owner", "o", "--zero-by", "2099-12-31", "--apply"}, 2, "is not a slug"},
		{"a zero-by before today", append(baselineArgs("3", "--apply"), "--zero-by", "2000-01-01"), 2, "before today"},
		{"a count of zero for a new baseline", baselineArgs("0", "--apply"), 2, "at least one finding"},
		{"a rule the book does not hold", append(baselineArgs("3", "--apply"), "--rule", "go.nothing.9"), 5, "go.nothing.9"},
	} {
		ends(t, tc.what, run(t, dir, env, tc.args...), tc.code, tc.says)
		unwritten(tc.what)
	}

	applyArgs := slices.Concat(args, []string{"--apply"})
	applied := run(t, dir, env, applyArgs...)
	ends(t, "baseline --apply", applied, 0, "baseline legacy-errors is recorded at 12 for go.errors.1")
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"id":"legacy-errors"`, `"rule":"go.errors.1"`, `"tool":"linter"`, `"count":12`, `"owner":"team-a"`, `"zero_by":"2099-12-31"`, "gragas baseline"} {
		if !strings.Contains(string(written), want) {
			t.Errorf("the baselines file lacks %q:\n%s", want, written)
		}
	}
	ends(t, "the same baseline again", run(t, dir, env, applyArgs...), 0, "nothing to do")
	if again, _ := os.ReadFile(file); string(again) != string(written) {
		t.Errorf("a second baseline left\n%s\nwant\n%s", again, written)
	}

	grow := []string{"baseline", "legacy-errors", "--count", "13", "--apply"}
	ends(t, "a count that would grow", run(t, dir, env, grow...), 5, "would grow from 12 to 13")
	if again, _ := os.ReadFile(file); string(again) != string(written) {
		t.Errorf("a refused growth left\n%s\nwant\n%s", again, written)
	}
	ends(t, "a lower count", run(t, dir, env, "baseline", "legacy-errors", "--count", "9", "--apply"), 0, "recorded at 9")
	ends(t, "a count of zero", run(t, dir, env, "baseline", "legacy-errors", "--count", "0", "--apply"), 0, "closed at zero")
	closed, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(closed), `"id":"legacy-errors"`) || !strings.Contains(string(closed), `"count":0`) {
		t.Fatalf("the closed baseline is not kept: %v\n%s", err, closed)
	}

	// a space of the team's own: a new baseline is refused, since it would
	// write the file whole, and the file is as it was
	hand := append([]byte(" "), closed...)
	if err := os.WriteFile(file, hand, 0o600); err != nil {
		t.Fatal(err)
	}
	other := []string{"baseline", "style-debt", "--rule", "go.errors.1", "--tool", "linter", "--count", "2", "--baseline-owner", "o", "--zero-by", "2099-12-31", "--ticket", "acme/api#12", "--apply"}
	ends(t, "a baseline into a file laid out by hand", run(t, dir, env, other...), 1, "not in canonical form")
	if again, _ := os.ReadFile(file); string(again) != string(hand) {
		t.Errorf("a refused baseline left\n%s\nwant\n%s", again, hand)
	}
}
