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

// linkBind is the bind of the link journey: go.errors.1, the must with its
// source and pair, to golangci-lint's errorlint, served by the stand-in.
func linkBind() []string {
	return []string{"bind", "go.errors.1", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
		"--value", "true", "--severity", "error", "--rung", "1", "--run-point", "commit"}
}

// linkConflict is the binding planted by hand on go.errors.2, the active may:
// the entry go.errors.1 is bound to, at another severity.
const linkConflict = "    bindings:\n      - {tool: golangci-lint, target: source, key: errorlint, severity: warning, rung: 1, run_point: commit}\n"

// linkWorld is the link journey's start: the promote rulebook with its may
// made active (bindRepo), the isolated environment of a rule command at 80
// columns, and the stand-in installed and approved as the plugin that serves
// golangci-lint. The stand-in is the Tool port, filled by its recordings, so no
// real linter runs.
func linkWorld(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir, env := bindRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	servedBy(t, dir, env)
	return dir, env
}

// linkBound is the link world with go.errors.1 promoted to trial and bound,
// each applied: the rulebook the pty's link case explains.
func linkBound(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir, env := linkWorld(t)
	for _, args := range [][]string{with([]string{"rule", "promote", "go.errors.1"}, append(decide(), "--apply")...), with(linkBind(), "--apply")} {
		if r := run(t, dir, env, args...); r.code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	return dir, env
}

// linkMasked is the transcript of args with what moves with the machine or
// the clock masked: the folder, a run's id, a plugin's digest and a date.
func linkMasked(dir string, args []string, r result) string {
	return runMasked(day.ReplaceAllString(scrub(recordMasked(args, r), dir), "<day>"))
}

// TestTheLinkJourney is the enforcement link's one longest path, on
// the built binary with its own home, state and settings: rule new writes a
// must; rule promote takes the must with a pair to trial; bind's plan shows the
// preset's diff and the standing before and after, and bind --apply writes the
// binding and one history line; explain reads the rule as planned, unproven;
// coverage reads the binding both ways; the tool's file bind wrote is the one
// preset makes, so preset's plan has nothing to do; a binding planted by hand
// on another rule at the same entry and another severity is the conflict
// conflicts lists, exit 1; tools names the stand-in as the plugin that serves
// golangci-lint; resolve lists the entry. Each step's
// output is a golden at 80 columns, compared and never written. Edge cases
// stay in each command's own journey and units (tests.journeys.5).
//
// Risk: the link commands each pass alone and not together: a bind that writes
// nothing the next command reads, a rule bound and not planned, unproven, a
// conflict the listing does not name, or a tool listed with no plugin.
// Owner: the gate, with the link's code reviewed against these expectations.
// Inputs: internal/journeys/testdata/history/rulebook with promoteRules and
// promoteSources (bindRepo), the stand-in plugin (configtest.StandinWasm via
// servedBy), the settings ruleEnv writes, and the goldens
// testdata/link-*-80.golden. The pty case "link" of ptyCases runs the explain
// at a terminal: 80 columns here, 60 and 40 at release.
// Planted failure: bind --apply that writes no binding stops the journey at
// the bind, naming the file.
func TestTheLinkJourney(t *testing.T) {
	t.Parallel()
	dir, env := linkWorld(t)
	step := func(name string, code int, args ...string) result {
		t.Helper()
		r := run(t, dir, env, args...)
		if r.code != code {
			t.Fatalf("%s: exit %d, want %d\n%s%s", name, r.code, code, r.stdout, r.stderr)
		}
		goldenShown(t, "link-"+name+"-80", linkMasked(dir, args, r))
		return r
	}
	// The world holds no history until a command writes one.
	lines := 0
	if _, err := os.Stat(filepath.Join(dir, "history.jsonl")); err == nil {
		lines = hist(t, dir)
	}

	step("rule-new", 0, append(newArgs(), "--apply")...)
	if hist(t, dir) != lines+1 || lastEnding(t, env) != "done" {
		t.Fatalf("rule new: history %d lines, ending %q, want %d and done", hist(t, dir), lastEnding(t, env), lines+1)
	}
	step("rule-promote", 0, with([]string{"rule", "promote", "go.errors.1"}, append(decide(), "--apply")...)...)
	lines = hist(t, dir)

	plan := step("bind-plan", 6, linkBind()...)
	if out := flat(plan.stdout); !strings.Contains(out, "Tool entries") || !strings.Contains(out, "errorlint error") || !strings.Contains(out, "Standing before and after") {
		t.Errorf("bind's plan shows no preset diff or standing:\n%s", plan.stdout)
	}
	if hist(t, dir) != lines {
		t.Fatalf("bind's plan wrote history: %d lines, want %d", hist(t, dir), lines)
	}
	step("bind-apply", 0, with(linkBind(), "--apply")...)
	if rules := read(t, dir, "language/go/rules/errors.yaml"); strings.Count(rules, "key: errorlint") != 1 || hist(t, dir) != lines+1 {
		t.Fatalf("bind --apply: language/go/rules/errors.yaml holds %d bindings of errorlint and history %d lines, want 1 and %d:\n%s",
			strings.Count(rules, "key: errorlint"), hist(t, dir), lines+1, rules)
	}

	if out := flat(step("explain", 0, "explain", "go.errors.1").stdout); !strings.Contains(out, "planned") || !strings.Contains(out, "unproven") {
		t.Errorf("explain does not read go.errors.1 as planned, unproven:\n%s", out)
	}
	if out := step("coverage", 0, "coverage").stdout; !strings.Contains(out, "errorlint") {
		t.Errorf("coverage does not list the bound entry:\n%s", out)
	}
	// bind --apply wrote the tool's file, so preset, reading the same rulebook,
	// makes the same file and has nothing to change.
	if _, err := os.Stat(presetOf(dir)); err != nil {
		t.Errorf("bind --apply wrote no %s: %v", presetFile, err)
	}
	if out := flat(step("preset", 0, "preset").stdout); !strings.Contains(out, "nothing to do") {
		t.Errorf("preset's plan changes what bind wrote:\n%s", out)
	}

	rules := read(t, dir, "language/go/rules/errors.yaml")
	planted := strings.Replace(rules, "        backs: statement\n  - id: go.errors.3", "        backs: statement\n"+linkConflict+"  - id: go.errors.3", 1)
	if planted == rules {
		t.Fatalf("the conflict was not planted: go.errors.2 does not end before go.errors.3 as the fixture has it:\n%s", rules)
	}
	filestest.WriteFile(t, filepath.Join(dir, "language", "go", "rules", "errors.yaml"), []byte(planted))
	if out := flat(step("conflicts", 1, "conflicts").stdout); !strings.Contains(out, "go.errors.1") || !strings.Contains(out, "go.errors.2") {
		t.Errorf("conflicts does not name both rules:\n%s", out)
	}

	if out := step("tools", 0, "tools").stdout; !strings.Contains(out, "standin") {
		t.Errorf("tools does not name the stand-in:\n%s", out)
	}
	if out := step("resolve", 0, "resolve").stdout; !strings.Contains(out, "errorlint") {
		t.Errorf("resolve does not list the entry:\n%s", out)
	}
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
