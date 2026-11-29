package journeys

import (
	"strings"
	"testing"
)

// ownRuleNew runs rule new --own with newArgs, under a statement and a
// decision title of its own, and --apply.
func ownRuleNew(t *testing.T, statement, title string) func(string, map[string]string) {
	t.Helper()
	return func(dir string, env map[string]string) {
		args := newArgs()
		for i, a := range args {
			switch a {
			case "Return errors, do not panic.":
				args[i] = statement
			case "Errors are returned":
				args[i] = title
			}
		}
		if r := run(t, dir, env, append(args, "--apply")...); r.code != 0 {
			t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
}

// keptBoth resolves each file the merge left in conflict as the person who
// keeps both sides does: main's file, then each entry side appended to the
// base.
func keptBoth(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	for name := range strings.FieldsSeq(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")) {
		ours, theirs := strings.SplitAfter(gitIn(t, dir, env, "show", ":2:"+name), "\n"), strings.SplitAfter(gitIn(t, dir, env, "show", ":3:"+name), "\n")
		n := 0
		for n < len(ours) && n < len(theirs) && ours[n] == theirs[n] {
			n++
		}
		// back to the start of side's first entry of its own: both sides'
		// entries may begin alike, as two slugs rule new made of one id do
		for n > 0 && (n == len(theirs) || !strings.HasPrefix(theirs[n], "  - ")) {
			n--
		}
		write(t, dir, name, strings.Join(ours, "")+strings.Join(theirs[n:], ""))
		gitIn(t, dir, env, "add", name)
	}
}

// mergedKeepingBoth is side merged into main with each conflict resolved by
// keeping both sides, left uncommitted.
func mergedKeepingBoth(t *testing.T, onSide, onMain func(string, map[string]string)) (dir string, env map[string]string) {
	t.Helper()
	dir, env = branched(t, onSide, onMain)
	_ = gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side")
	keptBoth(t, dir, env)
	return dir, env
}

// TestOneRenumberSettlesTheIDAndTheSlugsTwoBranchesTook: two branches each
// ran rule new --own, each taking go.errors.4 and the slugs rule new makes of
// it, decide-go-errors-4 and own-go-errors-4; merged keeping both, validate
// names the id and the decision written twice, with gragas rule renumber as
// the fix; guard lets the merge through, as it does the id; one renumber of
// the id gives the later rule go.errors.5, its decision decide-go-errors-5
// and its source own-go-errors-5, and validate, check and guard end done.
// Risk: guard refuses the merge as a change of the decision's cites no line
// records, or the renumber leaves a slug written twice.
func TestOneRenumberSettlesTheIDAndTheSlugsTwoBranchesTook(t *testing.T) {
	t.Parallel()
	dir, env := mergedKeepingBoth(t, ownRuleNew(t, "Wrap each error once.", "Errors are wrapped"), ownRuleNew(t, "Name each error type.", "Errors are named"))
	v := run(t, dir, env, "validate")
	if v.code == 0 {
		t.Fatalf("validate on the merge: exit 0, want the clash\n%s", v.stdout)
	}
	for _, want := range []string{"the id go.errors.4 is also at", "the decision decide-go-errors-4 is written twice", "gragas rule renumber"} {
		if !strings.Contains(flat(v.stdout+v.stderr), want) {
			t.Errorf("validate on the merge does not say %q:\n%s%s", want, v.stdout, v.stderr)
		}
	}
	s := staged(t, dir, env)
	allowed(t, "guard staged on the merge", s)
	commitAll(t, dir, env)
	// check holds the history to the merge, as a branch from it would
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase

	r := run(t, dir, env, with([]string{"rule", "renumber", "go.errors.4"}, append(why(), "--apply")...)...)
	allowed(t, "the renumber", r)
	rules, decisions := read(t, dir, "language/go/rules/errors.yaml"), read(t, dir, "decisions.yaml")
	for _, want := range []string{"- id: go.errors.5\n    statement: \"Wrap each error once.\"", "decision: decide-go-errors-5", "- ref: own-go-errors-5", "- id: go.errors.4\n    statement: \"Name each error type.\"", "decision: decide-go-errors-4"} {
		if !strings.Contains(rules, want) {
			t.Errorf("the rules after the renumber lack %q:\n%s", want, rules)
		}
	}
	if !strings.Contains(decisions, "- slug: decide-go-errors-5\n    title: Errors are wrapped") || strings.Count(decisions, "slug: decide-go-errors-4\n") != 1 {
		t.Errorf("the later decision is not decide-go-errors-5, or decide-go-errors-4 is still twice:\n%s", decisions)
	}
	if sources := read(t, dir, "sources.yaml"); !strings.Contains(sources, "- slug: own-go-errors-5") || !strings.Contains(sources, "locator: decide-go-errors-5") {
		t.Errorf("the later rule has no source of its own:\n%s", sources)
	}
	allowed(t, "validate after the renumber", run(t, dir, env, "validate"))
	allowed(t, "check after the renumber", run(t, dir, env, "check"))
	gitIn(t, dir, env, "add", "-A")
	allowed(t, "guard staged on the renumber", staged(t, dir, env))
}

// TestAMergeThatWritesAHandChosenSlugTwiceIsRefusedNamingIt: two branches
// each wrote a decision errors-policy of their own; merged keeping both,
// guard refuses naming the decision and gragas decision supersede, never a
// change of its cites. Risk: a slug the person chose is let through as one
// rule new made, or refused for a field neither side changed.
func TestAMergeThatWritesAHandChosenSlugTwiceIsRefusedNamingIt(t *testing.T) {
	t.Parallel()
	policy := func(title string) func(string, map[string]string) {
		return func(dir string, env map[string]string) {
			allowed(t, "decision new", run(t, dir, env, "decision", "new", "--decision-slug", "errors-policy", "--title", title,
				"--text", "Errors carry their cause.", "--rejected", "bare: loses where it failed", "--apply"))
		}
	}
	dir, env := mergedKeepingBoth(t, policy("Errors are wrapped"), policy("Errors are named"))
	r := staged(t, dir, env)
	refusedNaming(t, "a decision both sides wrote", r, "both sides add decision:errors-policy", "gragas decision supersede")
	if strings.Contains(r.stdout+r.stderr, "cites") {
		t.Errorf("the refusal reads the slug written twice as a change of cites:\n%s%s", r.stdout, r.stderr)
	}
}
