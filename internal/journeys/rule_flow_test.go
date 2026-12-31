package journeys

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"
)

// TestAPersonWritesARuleBindsPromotesAndProvesIt: in a new rulebook, a source,
// a decision, a rule that cites the source, its binding, its promotion and its
// proof are each a command, and the only files written by hand are the pair's
// two sides (spec flow 1). The new rule is go.errors.1, the part's first.
// Risk: a step of the flow that a person can only do by editing a file of the
// rulebook, or a promotion that does not take what these commands write.
func TestAPersonWritesARuleBindsPromotesAndProvesIt(t *testing.T) {
	t.Parallel()
	dir, env := testenv.TempDir(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	do := func(args ...string) result { return run(t, dir, env, args...) }
	must := func(args ...string) {
		t.Helper()
		if r := do(args...); r.code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	must(append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply")...)
	must("source", "new", "--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go", "--locator", "https://go.dev/doc/effective_go", "--apply")
	must("decision", "new", "--slug", "wrap", "--title", "Wrap errors", "--text", "The cause is kept.", "--rejected", "return it bare: the step is lost", "--apply")
	must("rule", "new", "--concern", "go.errors", "--statement", "Wrap an error.", "--strength", "must", "--source", "effective-go", "--apply")
	// Linux runs the sandboxed step of bind only behind the network block
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{"sandbox": "netblock"})
	installStandin(t, dir, env["GRAGAS_CONFIG"], proofBy{prog: "./internal/host/tool/testdata/standin/prog"}, do)
	put(t, dir, map[string]string{"seed/bad.txt": "BAD\n", "seed/good.txt": "fine\n"})
	bind := []string{"bind", "go.errors.1", "standin", "no-bad", "--value", "true", "--rung", "0", "--run-point", "push",
		"--bad", "seed/bad.txt", "--good", "seed/good.txt", "--pair-path", "src/x.txt", "--apply"}
	if _, err := sandbox.Check(sandbox.Folders{}, ""); errors.Is(err, sandbox.ErrNoSystem) {
		// a system with no network block runs no tool's program, so the flow ends here
		if r := do(bind...); r.code == 0 || !strings.Contains(flat(r.stdout+r.stderr), "no network block") {
			t.Errorf("bind with no block: exit %d, want refused for the block\n%s%s", r.code, r.stdout, r.stderr)
		}
		return
	}
	must(bind...)
	must("rule", "promote", "go.errors.1", "--decision", "wrap", "--apply")
	must("prove", "--apply")
	must("validate")
	if grid := gridAt(t, dir); !strings.Contains(grid, `"go.errors.1#`) || !strings.Contains(grid, `"pass"`) {
		t.Errorf("proof/grid.json holds no passing cell of go.errors.1:\n%s", grid)
	}
}
