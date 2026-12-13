package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

const exemptRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Log an error once.
    strength: may
    status: active
    origin: authored
    review_by: "2027-06-30"
    sources:
      - ref: effective-go
        backs: rule
`

// exemptRepo is the history rulebook with the kind platform-library declared
// and one active rule that exempts nothing, committed once in a repository of
// its own and branched as the gate's base.
func exemptRepo(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = historyRepo(t, ""), ruleEnv(t)
	edit(t, dir, "structure.yaml", "kinds: []", "kinds:\n  - slug: platform-library\n    name: Platform library")
	for name, body := range map[string]string{"language/go/rules/errors.yaml": exemptRules, "sources.yaml": promoteSources} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
	}
	env["GRAGAS_NAMES_FILE"] = ""
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	return dir, env
}

// TestRuleEditExemptKindWritesOneExemptionThatGuardAndCheckReplay: on an
// active rule with no exemption, --exempt-kind with --exempt-reason and
// --apply writes one exemptions entry of that kind and reason, and one
// history line of the edit; validate ends done; guard staged replays the
// line to the same plan and passes it, and committed, check ends done over
// the commit. The same kind again is refused (5) naming it, as is a kind the
// structure does not declare, and neither writes a file or a line.
// Risk: an exemption written beside the write path, so the replay of its
// line makes another plan and the hook refuses the command's own change; or a
// kind written twice, or one the structure lacks.
func TestRuleEditExemptKindWritesOneExemptionThatGuardAndCheckReplay(t *testing.T) {
	t.Parallel()
	dir, env := exemptRepo(t)
	args := []string{"rule", "edit", "go.errors.1", "--exempt-kind", "platform-library", "--exempt-reason", "a library built for every system"}
	r := run(t, dir, env, with(args, "--apply")...)
	if r.code != 0 || !strings.Contains(r.stdout, "done") {
		t.Fatalf("rule edit --exempt-kind: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	want := exemptRules + "    exemptions:\n      - kinds: [platform-library]\n        reason: a library built for every system\n"
	if got := read(t, dir, "language/go/rules/errors.yaml"); got != want {
		t.Errorf("the rules file is\n%s\nwant\n%s", got, want)
	}
	if got := hist(t, dir); got != 1 {
		t.Errorf("history holds %d lines, want 1", got)
	}
	if h := read(t, dir, "history.jsonl"); !strings.Contains(h, `"kind":"edit"`) || !strings.Contains(h, "--exempt-kind platform-library") {
		t.Errorf("the history line is not the edit with its command:\n%s", h)
	}
	if v := run(t, dir, env, "validate"); v.code != 0 {
		t.Errorf("validate exit %d\n%s%s", v.code, v.stdout, v.stderr)
	}
	gitIn(t, dir, env, "add", "-A")
	if s := staged(t, dir, env); s.code != 0 || s.stderr != "" {
		t.Fatalf("guard staged over the edit and its line: exit %d, want done (0) with nothing on standard error\n%s%s", s.code, s.stdout, s.stderr)
	}
	commitAll(t, dir, env)
	if c := gateCheck(t, dir, env); c.code != 0 || !strings.Contains(flat(c.stdout), "0 gate findings against base, 1 commit") {
		t.Fatalf("check after the edit: exit %d, want done (0) over 1 commit\n%s%s", c.code, c.stdout, c.stderr)
	}
	for _, tc := range []struct {
		args []string
		says string
	}{
		{with(args, "--apply"), "go.errors.1 already exempts the kind platform-library"},
		{[]string{"rule", "edit", "go.errors.1", "--exempt-kind", "batch", "--exempt-reason", "r", "--apply"}, `the exemption names the kind "batch", which is not in the structure`},
	} {
		x := run(t, dir, env, tc.args...)
		if x.code != 5 || !strings.Contains(flat(x.stdout+x.stderr), tc.says) {
			t.Errorf("gragas %s: exit %d, want refused (5) saying %q\n%s%s", strings.Join(tc.args, " "), x.code, tc.says, x.stdout, x.stderr)
		}
		if got := read(t, dir, "language/go/rules/errors.yaml"); got != want || hist(t, dir) != 1 {
			t.Errorf("gragas %s wrote:\n%s", strings.Join(tc.args, " "), got)
		}
	}
}

// TestTheDryRunOfAnExemptKindIsAGoldenAtThreeWidths: the plan of an
// exemption of a kind off a terminal, the reason quoted in the line that
// applies it, ending "declined" with exit 6, against goldens written only with
// -update by a person who reads the diff. Risk: a plan line that changes shape
// unseen, or a reason the line to paste does not carry whole.
func TestTheDryRunOfAnExemptKindIsAGoldenAtThreeWidths(t *testing.T) {
	t.Parallel()
	args := []string{"rule", "edit", "go.errors.1", "--exempt-kind", "platform-library", "--exempt-reason", "a library built for every system"}
	for _, cols := range []string{"80", "60", "40"} {
		t.Run("rule-exempt-declined-"+cols, func(t *testing.T) {
			dir, env := exemptRepo(t)
			env["COLUMNS"] = cols
			r := run(t, dir, env, args...)
			if r.code != 6 {
				t.Fatalf("exit %d, want 6\n%s%s", r.code, r.stdout, r.stderr)
			}
			uitest.Golden(t, "rule-exempt-declined-"+cols, "$ gragas "+strings.Join(args, " ")+"\n--- stdout\n"+r.stdout+"--- stderr\n"+r.stderr)
		})
	}
}
