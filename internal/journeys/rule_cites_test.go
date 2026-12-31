package journeys

import (
	"maps"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestASourceAndADecisionArePlannedThenWritten: in a new rulebook source new
// and decision new each write nothing without --apply, and with it change the
// rulebook's files; validate then ends done. No plugin is read.
// Risk: a plan that writes, or an apply that writes nothing.
func TestASourceAndADecisionArePlannedThenWritten(t *testing.T) {
	t.Parallel()
	dir, env := testenv.TempDir(t), ruleEnv(t)
	do := func(code int, args ...string) {
		t.Helper()
		if r := run(t, dir, env, args...); r.code != code {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	do(0, append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply")...)
	for _, line := range [][]string{
		{"source", "new", "--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go", "--locator", "https://go.dev/doc/effective_go"},
		{"decision", "new", "--slug", "wrap", "--title", "Wrap errors", "--text", "The cause is kept.", "--rejected", "return it bare: the step is lost"},
	} {
		before := filesBelow(t, dir)
		do(6, line...) // a plan alone ends declined
		if !maps.Equal(before, filesBelow(t, dir)) {
			t.Errorf("%s new wrote without --apply", line[0])
		}
		do(0, append(line, "--apply")...)
		if maps.Equal(before, filesBelow(t, dir)) {
			t.Errorf("%s new --apply wrote nothing", line[0])
		}
	}
	do(0, "validate")
}
