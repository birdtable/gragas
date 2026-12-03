package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestProveRunsACellAgainOnceTheCheckerCodeItsBindingNamesMoved is the
// checker code in a cell's key, end to end: a grid proven with the binding's
// checker code at one content is current over the same code, and plans its
// cell again once a file of checkers/<name>/ changes, though no rule, pair,
// tool or config did. Risk: a pass proven under old checker code kept, and
// counted, after the code behind the binding's checker name moved.
func TestProveRunsACellAgainOnceTheCheckerCodeItsBindingNamesMoved(t *testing.T) {
	t.Parallel()
	rules := strings.Replace(proveRules(), "        pair_path: errors.go\n", "        pair_path: errors.go\n        checker: wrap-plugin\n", 1)
	code := func(rule string) map[string]string {
		return map[string]string{
			"book/checkers/wrap-plugin/checker.yaml":   "format: 3\nname: wrap-plugin\ntool: lint-a\npublisher: team-a\ntests: testdata\n",
			"book/checkers/wrap-plugin/testdata/a.txt": "a case\n",
			"book/checkers/wrap-plugin/rule.yml":       rule,
		}
	}
	pw := newProveWorld(t, rules, code("id: wrap\n"))
	pw.w.SeedSchemas("v3/checker.schema.json")
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil || got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 {
		t.Fatalf("the first run: %+v, %v", got, err)
	}
	grid := read(t, pw.w, pw.root, proveGrid)
	dry := func(rule string) coreapi.Proved {
		t.Helper()
		files := code(rule)
		files[proveGrid] = grid
		again := newProveWorld(t, rules, files)
		again.w.SeedSchemas("v3/checker.schema.json")
		out, err := coreapi.Prove(t.Context(), again.ports, proveAsk(again.root, false))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if same := dry("id: wrap\n"); same.Run != 0 || same.Kept != 1 || !same.Current {
		t.Fatalf("the same checker code: run %d, kept %d, current %v; want the cell kept", same.Run, same.Kept, same.Current)
	}
	if moved := dry("id: wrap\nsays: more\n"); moved.Run != 1 || moved.Kept != 0 || moved.Current {
		t.Errorf("the checker code moved: run %d, kept %d, current %v; want the cell run again", moved.Run, moved.Kept, moved.Current)
	}
}

// TestProveRunsACellAgainOnceItsPluginMovedUnderTheSameToolVersion: the
// plugin that reads a tool's output is the cell's adapter, so a grid proven
// with the plugin at 1.0.0 is current under 1.0.0 and plans its cell again
// under 1.0.1, though the tool is 2.5.0 in both. Risk: a pass read by one
// plugin's parser kept after another release of the plugin replaced it.
func TestProveRunsACellAgainOnceItsPluginMovedUnderTheSameToolVersion(t *testing.T) {
	t.Parallel()
	pw := newProveWorldAt(t, "lint-a", "1.0.0", proveRules(), nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil || got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].ToolVersion != "2.5.0" {
		t.Fatalf("the first run: %+v, %v", got, err)
	}
	grid := read(t, pw.w, pw.root, proveGrid)
	dry := func(version string) coreapi.Proved {
		t.Helper()
		again := newProveWorldAt(t, "lint-a", version, proveRules(), map[string]string{proveGrid: grid})
		out, err := coreapi.Prove(t.Context(), again.ports, proveAsk(again.root, false))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if same := dry("1.0.0"); same.Run != 0 || same.Kept != 1 || !same.Current {
		t.Fatalf("the same plugin: run %d, kept %d, current %v; want the cell kept", same.Run, same.Kept, same.Current)
	}
	if moved := dry("1.0.1"); moved.Run != 1 || moved.Kept != 0 || moved.Current {
		t.Errorf("the plugin moved: run %d, kept %d, current %v; want the cell run again", moved.Run, moved.Kept, moved.Current)
	}
}
