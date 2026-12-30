package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestANewerImportOfACheckerAgesItsCell: a cell whose checker is taken from a
// rulebook the book imports or extends is proven on that pin of it: the grid
// stays, the pin moves and the cell is old. A checker of the book's own, and
// a pin the checker is not taken from, age nothing.
// Risk: a release ships a proof of code its consumers no longer load.
func TestANewerImportOfACheckerAgesItsCell(t *testing.T) {
	t.Parallel()
	const own = `{"name":"wrap-plugin","tool":"lint-a","publisher":"team-a","tests":"testdata"}`
	const taken = `{"name":"wrap-plugin","tool":"lint-a","publisher":"team-a","from":"shared-go"}`
	rules := proveRules()
	rules[0].Bindings[0].Checker = "wrap-plugin"
	imports := func(shared, other string) func(*model.Book) {
		return func(b *model.Book) {
			b.Identity.Imports = []model.Import{{Rulebook: "shared-go", Version: shared, Parts: []string{"go"}}, {Rulebook: "other-go", Version: other, Parts: []string{"go"}}}
		}
	}
	extends := func(version string) func(*model.Book) {
		return func(b *model.Book) { b.Identity.Extends = &model.Extends{Rulebook: "shared-go", Version: version} }
	}
	summed := func(c string) func(*model.Book) {
		return func(b *model.Book) {
			imports("2.0.0", "1.0.0")(b)
			b.Identity.Imports[0].ContentHash = model.Digest("sha256:" + strings.Repeat(c, 64))
		}
	}
	for _, tt := range []struct {
		name, checker string
		before, after func(*model.Book)
		old           int
	}{
		{"the import's version moves", taken, imports("2.0.0", "1.0.0"), imports("2.1.0", "1.0.0"), 1},
		{"the import's sum moves", taken, summed("a"), summed("b"), 1},
		{"the parent's version moves", taken, extends("2.0.0"), extends("2.1.0"), 1},
		{"another import moves", taken, imports("2.0.0", "1.0.0"), imports("2.0.0", "1.1.0"), 0},
		{"the book's own checker", own, imports("2.0.0", "1.0.0"), imports("2.1.0", "1.0.0"), 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := func(pins func(*model.Book), grid string) proveWorld {
				more := map[string]string{
					"book/checkers.jsonl": declared(tt.checker),
				}
				if tt.checker == own {
					more["checkers/wrap-plugin/testdata/a.txt"] = "a\n"
				}
				if grid != "" {
					more[proveGrid] = grid
				}
				pw := newProveWorld(t, rules, more, func(b *model.Book) { b.Identity.Tested = testedIdentity("0.3.0").Tested }, pins)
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
