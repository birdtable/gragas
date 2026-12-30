package coreapi_test

import (
	"maps"
	"path"
	"regexp"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseHoldsNoCheckerOfABindingWithNoCurrentProof: go.errors.1 names the
// checker wrap-plugin, whose files the release is given. With a
// passing cell of today's inputs the release is not refused; with none, with one
// proven on other checker files, with one whose age nothing here compares, with a
// failing one, and with a tested version that has none, it is, naming the rule
// and the command that proves it. Risk: a release that ships code into other
// repositories on no proof.
func TestAReleaseHoldsNoCheckerOfABindingWithNoCurrentProof(t *testing.T) {
	t.Parallel()
	files := map[string]string{"checkers/wrap-plugin/src.js": "source\n", "checkers/wrap-plugin/run.wasm": "built\n"}
	grid := gridProvedIn(t, releasedProveWorld(t, "lint-a", files))
	failing := strings.ReplaceAll(grid, `"pass"`, `"fail"`)
	if failing == grid {
		t.Fatalf("the grid holds no pass to fail:\n%s", grid)
	}
	one := regexp.MustCompile(`\{\s*"tool": "lint-a",\s*"version": "2\.5\.0"\s*\}`)
	wider := one.ReplaceAllString(grid, `$0, {"tool": "lint-a", "version": "2.6.0"}`)
	if wider == grid {
		t.Fatalf("the grid's tested set names no lint-a 2.5.0:\n%s", grid)
	}
	moved := map[string]string{proveGrid: grid, "checkers/wrap-plugin/src.js": "other source\n"}
	for name, c := range map[string]struct {
		tool    string
		more    map[string]string
		refused bool
	}{
		"a current proof":                   {"lint-a", map[string]string{proveGrid: grid}, false},
		"no proof":                          {"lint-a", nil, true},
		"a proof of other checker files":    {"lint-a", moved, true},
		"a proof whose age none compares":   {"lint-b", map[string]string{proveGrid: grid}, true},
		"a failing cell":                    {"lint-a", map[string]string{proveGrid: failing}, true},
		"a tested version that has no cell": {"lint-a", map[string]string{proveGrid: wider}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := maps.Clone(files)
			maps.Copy(all, c.more)
			got := checkerPlanOf(t, releasedProveWorld(t, c.tool, all))
			said := ""
			for _, r := range got.Refused {
				if strings.Contains(r.Why, "go.errors.1") && strings.Contains(r.Why, "gragas prove --apply") {
					said = r.Subject
				}
			}
			if c.refused != (said != "") {
				t.Errorf("refused %+v; want the checker's proof refused: %v", got.Refused, c.refused)
			}
			if c.refused && !strings.Contains(said, "wrap-plugin") {
				t.Errorf("the refusal is of %q, want it to name wrap-plugin", said)
			}
		})
	}
}

// releasedProveWorld is tabledProveWorldServing with a min_engine a release can
// name.
func releasedProveWorld(t *testing.T, tool string, more map[string]string) proveWorld {
	t.Helper()
	row := `{"name":"wrap-plugin","tool":"lint-a","publisher":"team-a","tests":"src.js"}` + "\n"
	files := map[string]string{"book/checkers.jsonl": row}
	maps.Copy(files, more)
	return newProveWorldServingOf(t, tool, proveBookValue(checked, func(b *model.Book) {
		b.Identity.Tested.MinEngine = "0.13.0"
		b.Identity.Governance.CheckerPublishers = []string{"team-a"}
	}), files)
}

// checkerPlanOf is the plan of a release of pw's book with its built checkers
// given.
func checkerPlanOf(t *testing.T, pw proveWorld) coreapi.ReleasePlan {
	t.Helper()
	pw.w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	assets := map[string]string{"release/actions.json": actionsTable(t)}
	for file, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", file)] = body
	}
	pw.w.SeedAssets(assets)
	held := map[model.PluginRef]model.PluginBundle{}
	for _, name := range []string{"lint-a", "lint-b"} {
		held[model.PluginRef{Name: name, Version: "1.0.0"}] = model.PluginBundle{Locked: proveBundle, Read: proveBundle}
	}
	pw.w.SeedBundles(string(pw.root), held)
	checkersCommitted(t, pw.w, pw.root, porttest.Repo{})
	// the fake opens a folder it was seeded with and no other
	pw.w.Seed(builtCheckers, map[string]string{"wrap-plugin/run.wasm": "built\n"})
	pw.w.Seed(builtCheckers+"/wrap-plugin", map[string]string{"run.wasm": "built\n"})
	got, err := coreapi.PlanRelease(t.Context(), pw.ports, checkersAsk(t, pw.root, coreapi.Releases{Contracts: pw.ports.Schema}))
	if err != nil {
		t.Fatal(err)
	}
	return got
}
