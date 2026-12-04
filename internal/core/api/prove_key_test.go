package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
// plugin that reads a tool's output is in the cell's key by its version and
// its bundle's digest, so a grid proven with one bundle at 1.0.0 is current
// over that bundle and plans its cell again under 1.0.1, or under another
// bundle at 1.0.0, which opens once it is approved too (an approval binds a
// digest, not a version), though the tool is 2.5.0 throughout. Risk: a pass
// read by one plugin's parser kept after other plugin bytes replaced it.
func TestProveRunsACellAgainOnceItsPluginMovedUnderTheSameToolVersion(t *testing.T) {
	t.Parallel()
	pw := newProveWorldAt(t, "lint-a", "1.0.0", proveRules(), nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil || got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].ToolVersion != "2.5.0" {
		t.Fatalf("the first run: %+v, %v", got, err)
	}
	grid := read(t, pw.w, pw.root, proveGrid)
	dry := func(version string, bundle model.Digest) coreapi.Proved {
		t.Helper()
		again := newProveWorldAt(t, "lint-a", version, proveRules(), map[string]string{proveGrid: grid})
		again.w.SeedBundles(string(again.root), map[model.PluginRef]model.PluginBundle{{Name: "standin-lint-a", Version: version}: {Locked: bundle}})
		out, err := coreapi.Prove(t.Context(), again.ports, proveAsk(again.root, false))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if same := dry("1.0.0", proveBundle); same.Run != 0 || same.Kept != 1 || !same.Current {
		t.Fatalf("the same plugin: run %d, kept %d, current %v; want the cell kept", same.Run, same.Kept, same.Current)
	}
	if moved := dry("1.0.1", proveBundle); moved.Run != 1 || moved.Kept != 0 || moved.Current {
		t.Errorf("the plugin moved: run %d, kept %d, current %v; want the cell run again", moved.Run, moved.Kept, moved.Current)
	}
	other := model.Digest("sha256:" + strings.Repeat("c2", 32))
	if rebuilt := dry("1.0.0", other); rebuilt.Run != 1 || rebuilt.Kept != 0 || rebuilt.Current {
		t.Errorf("another bundle at 1.0.0: run %d, kept %d, current %v; want the cell run again", rebuilt.Run, rebuilt.Kept, rebuilt.Current)
	}
}

// opening is a Plugins that, on each Open, tries the root lock of the root
// and keeps whether it was free.
type opening struct {
	port.Plugins
	lock port.Lock
	free *[]bool
}

func (o opening) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	h, err := o.lock.Take(ctx, model.Root(root), model.RootLock)
	*o.free = append(*o.free, err == nil)
	if err == nil {
		if err := o.lock.Release(h); err != nil {
			return nil, err
		}
	}
	return o.Plugins.Open(ctx, root, ref)
}

// TestAnApplyOpensItsPluginsUnderTheRootLockAndADryRunHoldsNone: the bundle
// digest an apply keys its cells by is read under the root lock, so the
// plugin it names is opened under it too, and a plugin add, a write under
// that lock, cannot land between the open and the read. A dry run writes
// nothing and holds no lock: beside a writer it plans rather than ending busy,
// and its plan is made again by the apply. Risk: cells run by one bundle keyed
// by the digest of the bundle installed after it; a dry run that waits on a
// writer or blocks one.
func TestAnApplyOpensItsPluginsUnderTheRootLockAndADryRunHoldsNone(t *testing.T) {
	t.Parallel()
	free := func(apply bool) []bool {
		t.Helper()
		pw := newProveWorld(t, proveRules(), nil)
		var free []bool
		pw.ports.Plugins = opening{Plugins: pw.ports.Plugins, lock: pw.ports.Lock, free: &free}
		if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, apply)); err != nil {
			t.Fatal(err)
		}
		return free
	}
	if got := free(true); len(got) == 0 || slices.Contains(got, true) {
		t.Errorf("an apply found the root lock free at an open: %v", got)
	}
	if got := free(false); len(got) == 0 || slices.Contains(got, false) {
		t.Errorf("a dry run held the root lock at an open: %v", got)
	}
	pw := newProveWorld(t, proveRules(), nil)
	pw.w.HoldLock(pw.root, model.RootLock, time.Date(2026, 11, 29, 9, 59, 0, 0, time.UTC).Unix())
	dry, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil || dry.Word != model.Done || dry.Run != 1 || dry.Wrote {
		t.Errorf("a dry run beside a writer: %+v, %v; want the one case planned", dry, err)
	}
}
