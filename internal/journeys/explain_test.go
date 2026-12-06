package journeys

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// explainRules is coverRules with an alias on the first rule, which a rule
// renumbered keeps (S62).
func explainRules() string {
	return strings.Replace(coverRules, "    strength: must\n", "    aliases: [go.errors.9]\n    strength: must\n", 1)
}

func explainRun(t *testing.T, dir string, args ...string) result {
	t.Helper()
	env, _ := folders(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	return run(t, dir, env, args...)
}

// TestTheExplainAndResolveGoldens: explain of a rule by its id and by an alias, of an
// entry a rule holds and of one no rule holds, of an id no rule has, and
// resolve over a rulebook of one layer, each at 80 columns against its golden
// (cli.look.8). Risk: an alias that does not reach its rule, an unmapped entry
// that does not name its tool, or a resolve with no layer.
func TestTheExplainAndResolveGoldens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		args  []string
		code  int
		wants string
	}{
		{"explain-rule", []string{"explain", "go.errors.1"}, 0, "go.errors.1:"},
		{"explain-alias", []string{"explain", "go.errors.9"}, 0, "go.errors.9 is now go.errors.1"},
		{"explain-entry", []string{"explain", "golangci-lint", "errorlint"}, 0, "go.errors.1"},
		{"explain-unmapped", []string{"explain", "golangci-lint", "unused"}, 0, "unmapped: no rule explains this entry (golangci-lint)"},
		{"explain-no-rule", []string{"explain", "go.errors.77"}, 2, "no rule has the id"},
		{"resolve-one-layer", []string{"resolve"}, 0, "2 entries in 1 layer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := rulebook(t, map[string]string{"language/go/rules/errors.yaml": explainRules()})
			r := explainRun(t, dir, tc.args...)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.wants) {
				t.Errorf("exit %d, want %d naming %q\n%s%s", r.code, tc.code, tc.wants, r.stdout, r.stderr)
			}
			uitest.Golden(t, tc.name+"-80", transcript(tc.args, r))
		})
	}
}

// TestExplainAndResolveAreOneDocumentEachUnderJSON.
func TestExplainAndResolveAreOneDocumentEachUnderJSON(t *testing.T) {
	t.Parallel()
	dir := rulebook(t, map[string]string{"language/go/rules/errors.yaml": explainRules()})
	var e struct {
		Contract, Command, Word string
		Alias                   string
		Rules                   []struct{ Rule, Standing string }
		Unmapped                bool
	}
	r := explainRun(t, dir, "explain", "go.errors.9", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &e); err != nil || r.code != 0 || e.Command != "explain" || e.Alias != "go.errors.1" || len(e.Rules) != 1 || e.Rules[0].Rule != "go.errors.1" {
		t.Errorf("explain: %v, exit %d, %+v\n%s", err, r.code, e, r.stdout)
	}
	var d struct {
		Command string
		Layers  []string
		Entries []struct{ Rule, Layer, How string }
	}
	r = explainRun(t, dir, "resolve", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil || r.code != 0 || d.Command != "resolve" || len(d.Layers) != 1 || len(d.Entries) != 2 || d.Entries[0].How != "set" {
		t.Errorf("resolve: %v, exit %d, %+v\n%s", err, r.code, d, r.stdout)
	}
}

// TestAnOverlayWhoseParentIsNotFetchedEndsNotReadyNamingThePin: resolve writes
// nothing, so it reads the parent's release from the cache alone and fetches
// nothing (A10): with none there, git named, it ends not ready (exit 4) naming
// the pin and gragas fetch --apply, which fetches it, and the cache stays empty.
// Once a change with --apply fetched the stand-in it resolves, and each entry
// names the layer it came from (A50).
func TestAnOverlayWhoseParentIsNotFetchedEndsNotReadyNamingThePin(t *testing.T) {
	t.Parallel()
	dir, env := overlayRepo(t), ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	r := run(t, dir, env, "resolve")
	if r.code != 4 || !strings.Contains(flat(r.stdout+r.stderr), "the parent fixture-parent 0.9.0 is not in the releases cache, and this command fetches nothing") || cachedParent(t, env) {
		t.Fatalf("resolve: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	uitest.Golden(t, "resolve-parent-not-fetched-80", transcript([]string{"resolve"}, r))
	localParent(t, dir, env)
	fetchParent(t, dir, env)
	r = run(t, dir, env, "resolve")
	if r.code != 0 || !strings.Contains(r.stdout, "layers, root first: fixture-parent") {
		t.Fatalf("resolve with the parent: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	uitest.Golden(t, "resolve-overlay-80", transcript([]string{"resolve"}, r))
}

// explainGrid is a proof grid of explainRules' two bindings, as the contract
// writes it: go.errors.1's errorlint passes under golangci-lint 2.1.0, and
// go.errors.2's recommended was not run, having no pair. Each cell names its
// binding by the rule's id and the digest of what decides the binding
// (proof.BindingText), so a change to what a binding's text is made of
// matches no cell here, and the goldens below show it.
const explainGrid = `{
  "cells": [
    {
      "adapter_version": "1.0.0",
      "binding": "go.errors.1#63fae9b5288613070dfddb549beb9a50fc11bf8e15e42b2aae0d729809d245de",
      "result": "pass",
      "run_level": "pair",
      "rung": 1,
      "tool": "golangci-lint",
      "tool_version": "2.1.0"
    },
    {
      "binding": "go.errors.2#22aafc53a793bae7456bd3d5ab45985cc463d0e8a05cbd386fc4fad6ed7751d6",
      "reason": "no pair",
      "result": "not run",
      "run_level": "pair",
      "tool": "golangci-lint",
      "tool_version": "2.1.0"
    }
  ],
  "contract": "1.3"
}
`

// TestExplainShowsTheProofGridsCells: explain reads proof/grid.json and shows
// the cells behind each binding's proof. A passing cell makes go.errors.1
// enforced; with a tested set that names a second version of the tool, that
// version has no cell, reads not run, and the rule is planned and unproven
// again (S32). A failing cell leaves it planned and unproven, the cell shown
// failing. A not-run cell names its reason. Risk: an explain that still reads
// the empty grid, a failing pair counted as enforced, or a truth shown with no
// cell behind it.
func TestExplainShowsTheProofGridsCells(t *testing.T) {
	t.Parallel()
	tested := vIdentity + "tested:\n  tools:\n    - {name: golangci-lint, version: 2.1.0}\n    - {name: golangci-lint, version: 2.2.0}\n  min_engine: 0.1.0\n"
	failing := strings.Replace(explainGrid, `"result": "pass"`, `"result": "fail"`, 1)
	cases := []struct {
		name     string
		identity string
		grid     string
		args     []string
		wants    string
	}{
		{"explain-grid-pass", vIdentity, explainGrid, []string{"explain", "go.errors.1"}, "go.errors.1: enforced"},
		{"explain-grid-fail", vIdentity, failing, []string{"explain", "go.errors.1"}, "go.errors.1: planned, unproven"},
		{"explain-grid-untested", tested, explainGrid, []string{"explain", "go.errors.1"}, "not in the grid"},
		{"explain-grid-not-run", vIdentity, explainGrid, []string{"explain", "go.errors.2"}, "no pair"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := rulebook(t, map[string]string{"rulebook.yaml": tc.identity, "language/go/rules/errors.yaml": explainRules(), "proof/grid.json": tc.grid})
			r := explainRun(t, dir, tc.args...)
			if r.code != 0 || !strings.Contains(r.stdout, tc.wants) {
				t.Errorf("exit %d, want 0 naming %q\n%s%s", r.code, tc.wants, r.stdout, r.stderr)
			}
			uitest.Golden(t, tc.name+"-80", transcript(tc.args, r))
		})
	}
}
