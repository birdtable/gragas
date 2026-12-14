package journeys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// linkWorld is the link world's start: the promote rulebook with its may
// made active (bindRepo), the isolated environment at 80 columns, and the
// stand-in installed and approved as the plugin that serves golangci-lint. The
// stand-in is the Tool port, filled by its recordings, so no real linter runs.
func linkWorld(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir, env := bindRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	servedBy(t, dir, env)
	return dir, env
}

// linkBound is the link world with go.errors.1, the must with its source and
// pair, in trial and bound to golangci-lint's errorlint, as its rules file
// holds them, and the tool's preset written: the rulebook the pty's link case
// explains.
func linkBound(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir, env := linkWorld(t)
	rules := read(t, dir, "language/go/rules/errors.yaml")
	const proposed = "    strength: must\n    status: proposed\n    origin: authored\n    sources:\n      - ref: effective-go\n        backs: rule\n    pairs:\n      - number: 1\n        target: source\n"
	const trial = "    strength: must\n    status: trial\n    origin: authored\n    sources:\n      - ref: effective-go\n        backs: rule\n    pairs:\n      - number: 1\n        target: source\n" +
		"    bindings:\n      - {tool: golangci-lint, target: source, key: errorlint, value: true, severity: error, rung: 1, run_point: commit}\n"
	bound := strings.Replace(rules, proposed, trial, 1)
	if bound == rules {
		t.Fatalf("go.errors.1 is not the proposed must the fixture has:\n%s", rules)
	}
	filestest.WriteFile(t, filepath.Join(dir, "language", "go", "rules", "errors.yaml"), []byte(bound))
	if r := run(t, dir, env, "preset", "--apply"); r.code != 0 {
		t.Fatalf("preset --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	return dir, env
}

// goldenShown is uitest.Golden that, when the golden is missing or differs,
// logs what the run printed: every line, quoted, for a missing golden, and the
// lines that differ for one that differs, so a golden first written from a
// run on a machine that may not write one is read from that run's log. A run
// that matches logs nothing.
func goldenShown(t *testing.T, name, got string) {
	t.Helper()
	have := strings.TrimRight(got, " \n") + "\n"
	want, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
	switch {
	case updating(os.Args[1:]):
	case errors.Is(err, fs.ErrNotExist):
		var b strings.Builder
		for l := range strings.SplitSeq(strings.TrimSuffix(have, "\n"), "\n") {
			fmt.Fprintf(&b, "%q\n", l)
		}
		// An error, not uitest.Golden's fatal: the journey goes on, so one run's log
		// carries every missing golden.
		t.Errorf("golden %s is missing; the run printed, a line to a quoted string:\n%s", name, b.String())
		return
	case err == nil && string(want) != have:
		g, w := strings.Split(have, "\n"), strings.Split(string(want), "\n")
		var b strings.Builder
		for i := range max(len(g), len(w)) {
			gl, wl := "<none>", "<none>"
			if i < len(g) {
				gl = fmt.Sprintf("%q", g[i])
			}
			if i < len(w) {
				wl = fmt.Sprintf("%q", w[i])
			}
			if gl != wl {
				fmt.Fprintf(&b, "line %d: got %s, golden %s\n", i+1, gl, wl)
			}
		}
		t.Logf("golden %s differs:\n%s", name, b.String())
	}
	uitest.Golden(t, name, got)
}
