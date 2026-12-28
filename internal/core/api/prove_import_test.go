package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestANewerImportOfACheckerAgesItsCell: a cell whose checker is taken from a
// rulebook the book imports or extends is proven on that pin of it: the grid
// stays, the pin moves and the cell is old. A checker of the book's own, and
// a pin the checker is not taken from, age nothing.
// Risk: a release ships a proof of code its consumers no longer load.
func TestANewerImportOfACheckerAgesItsCell(t *testing.T) {
	t.Parallel()
	const own = "format: 3\nname: wrap-plugin\ntool: lint-a\npublisher: team-a\ntests: testdata\n"
	const taken = "format: 3\nname: wrap-plugin\ntool: lint-a\npublisher: team-a\nfrom: shared-go\n"
	rules := strings.Replace(proveRules(), "        pair_path: errors.go\n", "        pair_path: errors.go\n        checker: wrap-plugin\n", 1)
	imports := func(shared, other string) string {
		return "imports:\n  - rulebook: shared-go\n    version: " + shared + "\n    parts: [go]\n  - rulebook: other-go\n    version: " + other + "\n    parts: [go]\n"
	}
	extends := func(version string) string {
		return "extends:\n  rulebook: shared-go\n  version: " + version + "\n"
	}
	sum := func(c string) string { return "    content_hash: sha256:" + strings.Repeat(c, 64) + "\n" }
	summed := func(c string) string {
		return strings.Replace(imports("2.0.0", "1.0.0"), "    parts: [go]\n", "    parts: [go]\n"+sum(c), 1)
	}
	for _, tt := range []struct {
		name, checker, before, after string
		old                          int
	}{
		{"the import's version moves", taken, imports("2.0.0", "1.0.0"), imports("2.1.0", "1.0.0"), 1},
		{"the import's sum moves", taken, summed("a"), summed("b"), 1},
		{"the parent's version moves", taken, extends("2.0.0"), extends("2.1.0"), 1},
		{"another import moves", taken, imports("2.0.0", "1.0.0"), imports("2.0.0", "1.1.0"), 0},
		{"the book's own checker", own, imports("2.0.0", "1.0.0"), imports("2.1.0", "1.0.0"), 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := func(pins, grid string) proveWorld {
				more := map[string]string{
					"book/rulebook.yaml":                     bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n  min_engine: 0.3.0\n" + pins,
					"book/checkers/wrap-plugin/checker.yaml": tt.checker,
				}
				if tt.checker == own {
					more["book/checkers/wrap-plugin/testdata/a.txt"] = "a\n"
				}
				if grid != "" {
					more[proveGrid] = grid
				}
				pw := newProveWorld(t, rules, more)
				pw.w.SeedSchemas("v3/checker.schema.json")
				return pw
			}
			first := world(tt.before, "")
			rep, err := coreapi.LoadBook(t.Context(), first.ports, first.root)
			if err != nil || len(rep.Findings) > 0 {
				t.Fatalf("the rulebook: %v, %+v", err, rep.Findings)
			}
			got, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true))
			if err != nil || !got.Wrote || len(got.Cells) != 1 {
				t.Fatalf("the grid to judge: %+v, %v", got, err)
			}
			grid := read(t, first.w, first.root, proveGrid)
			same := world(tt.before, grid)
			if found := proofCheck(t, same.w, same.root, true); len(found.Proof) != 0 {
				t.Fatalf("nothing moved: %+v", found.Proof)
			}
			moved := world(tt.after, grid)
			if found := proofCheck(t, moved.w, moved.root, true); len(found.Proof) != tt.old {
				t.Errorf("proof findings %+v after the pin moved, want %d", found.Proof, tt.old)
			}
		})
	}
}
