package journeys

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// fixRepo is the fix journeys' rulebook: go.errors.1 taken by two rules, as
// two merged branches leave it, go.errors.2 citing no source, and a source
// the book holds to cite.
func fixRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal/journeys/testdata/fix/book"), dir)
	return dir
}

// fixPicks are the two corrections of the journey, the renumber with the
// decision it stands on.
func fixPicks() []string {
	return []string{"fix", "--pick", "go.errors.1:renumber", "--pick", "go.errors.2:cite=effective-go",
		"--decision-slug", "own-ids", "--decision-title", "Two branches took one id", "--decision-text", "Give the later rule a number of its own."}
}

// citesNothing is whether attention's listing holds go.errors.2 citing no
// source.
func citesNothing(out string) bool {
	return slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
		return strings.Contains(l, "go.errors.2") && strings.Contains(l, "cites no source")
	})
}

// TestFixMendsAClashAndAMissingSourceInOnePlan: over a rulebook with an id two
// rules took and a rule that cites no source, fix offers both; picking both
// is one plan, applied with one yes, that appends one history line for each;
// committed, check ends done, so guard staged replays the line to the same
// plan; and attention no longer lists the missing source. Risk: two plans
// where one was asked for, a line that replays to another change, or a fix
// that leaves the finding it was picked for.
func TestFixMendsAClashAndAMissingSourceInOnePlan(t *testing.T) {
	t.Parallel()
	dir, env := fixRepo(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase

	if a := run(t, dir, env, "attention"); !citesNothing(a.stdout) {
		t.Fatalf("attention before the fix does not list go.errors.2 citing no source: exit %d\n%s%s", a.code, a.stdout, a.stderr)
	}
	out := run(t, dir, env, with(fixPicks(), "--apply")...)
	if out.code != 0 || !strings.Contains(out.stdout, "done") {
		t.Fatalf("fix: exit %d\n%s%s", out.code, out.stdout, out.stderr)
	}
	rules := read(t, dir, "language/go/rules/errors.yaml")
	if !strings.Contains(rules, "  - id: go.errors.3\n    statement: Return an error.\n") || !strings.Contains(rules, "effective-go") {
		t.Errorf("the rules do not hold both corrections:\n%s", rules)
	}
	var kinds []string
	for line := range strings.Lines(read(t, dir, "history.jsonl")) {
		for _, k := range []string{"renumber", "edit"} {
			if strings.Contains(line, `"kind":"`+k+`"`) && strings.Contains(line, "gragas fix ") {
				kinds = append(kinds, k)
			}
		}
	}
	if !slices.Equal(kinds, []string{"renumber", "edit"}) {
		t.Errorf("history holds %v of fix, want one line for the renumber and one for the cite:\n%s", kinds, read(t, dir, "history.jsonl"))
	}
	commitAll(t, dir, env)
	if r := gateCheck(t, dir, env); r.code != 0 || !strings.Contains(flat(r.stdout), "0 gate findings against base, 1 commit") {
		t.Fatalf("check after the fix: exit %d, want done (0) over 1 commit\n%s%s", r.code, r.stdout, r.stderr)
	}
	if a := run(t, dir, env, "attention"); a.code != 0 || citesNothing(a.stdout) {
		t.Errorf("attention after the fix: exit %d, still lists go.errors.2 citing no source\n%s%s", a.code, a.stdout, a.stderr)
	}
}

// TestFixOffATerminal: a bare fix in a script prints its help and ends on
// usage, 2 (cli.commands.12); a pick fix does not offer for that rule is
// refused, naming what is offered; and what fix offers nothing for is listed
// as "no fix offered" with the command that mends it by hand. One golden
// holds the three. Risk: a script that hangs on a menu nobody answers, or
// a pick the command behind it would plan though fix never offered it.
func TestFixOffATerminal(t *testing.T) {
	t.Parallel()
	dir, env := fixRepo(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	var got strings.Builder
	for _, tc := range []struct {
		args []string
		says string
	}{
		{[]string{"fix"}, "gragas fix [--flags]"},
		{[]string{"fix", "--pick", "go.errors.2:confirm"}, "confirm is not offered for go.errors.2: it is offered cite, owner"},
	} {
		r := run(t, dir, env, tc.args...)
		if r.code != 2 || !strings.Contains(flat(r.stdout+r.stderr), tc.says) {
			t.Errorf("gragas %s: exit %d, want 2 saying %q\n%s%s", strings.Join(tc.args, " "), r.code, tc.says, r.stdout, r.stderr)
		}
		got.WriteString(transcript(tc.args, r))
	}
	if s := got.String(); !strings.Contains(s, "no fix offered  go.errors.2: it has no example pair") || !strings.Contains(s, "by hand: add good.* and bad.*") {
		t.Errorf("the finding with no fix is not listed with its hand command:\n%s", s)
	}
	uitest.Golden(t, "fix-off-terminal", got.String())
}
