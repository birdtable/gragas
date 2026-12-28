package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const checkerDeclared = "format: 3\nname: wrap-plugin\ntool: lint-a\npublisher: team-a\ntests: testdata\n"

// checkerRules is the prove rules with their binding naming a checker.
func checkerRules() string {
	return strings.Replace(proveRules(), "        pair_path: errors.go\n", "        pair_path: errors.go\n        checker: wrap-plugin\n", 1)
}

// noChecker lists no file of the checker wrap-plugin.
type noChecker struct{ port.Tree }

func (n noChecker) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	if dir == "checkers/wrap-plugin" {
		return nil, nil
	}
	return n.Tree.List(root, dir, scope)
}

// tabledProveWorld is the prove world with its rulebook kept as tables in
// book/, below the repository's root, its binding naming the checker
// wrap-plugin, whose files stand at the root's checkers/, where the format
// puts them. more are further files of the repository.
func tabledProveWorld(t *testing.T, more map[string]string) proveWorld {
	t.Helper()
	return tabledProveWorldServing(t, "lint-a", more)
}

// tabledProveWorldServing is tabledProveWorld with tool as the one served.
func tabledProveWorldServing(t *testing.T, tool string, more map[string]string) proveWorld {
	t.Helper()
	pw := newProveWorldServing(t, tool, checkerRules(), map[string]string{
		"book/checkers/wrap-plugin/checker.yaml":   checkerDeclared,
		"book/checkers/wrap-plugin/testdata/a.txt": "a case\n",
	})
	pw.w.SeedSchemas("v3/checker.schema.json")
	rep, err := coreapi.LoadBook(t.Context(), pw.ports, pw.root)
	if err != nil || len(rep.Findings) > 0 {
		t.Fatalf("the rulebook in the old form: %v, %+v", err, rep.Findings)
	}
	mark, err := json.Marshal(map[string]any{"contract": 3, "name": rep.Book.Identity.Name})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"book/" + format.RulebookFile:      string(mark) + "\n",
		"book/pairs/go.errors.1/1/good.go": "package x\n",
		"book/pairs/go.errors.1/1/bad.go":  "package x // bad\n",
	}
	files["book/checkers.jsonl"] = `{"name":"wrap-plugin","tool":"lint-a","publisher":"team-a"}` + "\n"
	maps.Copy(files, more)
	pw.w.Seed(string(pw.root), files)
	// a load hands the store rulebook.json as one line
	pw.w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		return rep.Book, string(data) == string(mark)+" \n"
	})
	return pw
}

// TestProveOfATableRulebookBelowTheRootRunsACellAgainOnceItsCheckerMoved:
// Risk: a pass proven under old checker code kept, and counted, where the
// rulebook's folder lies below the root and the checker does not.
func TestProveOfATableRulebookBelowTheRootRunsACellAgainOnceItsCheckerMoved(t *testing.T) {
	t.Parallel()
	const rule, note = "checkers/wrap-plugin/rule.yml", "checkers/wrap-plugin/lib/note.txt"
	before := map[string]string{rule: "id: wrap\n", note: "a note\n"}
	for _, c := range []struct {
		name  string
		after map[string]string
		run   int
	}{
		{"nothing moved", before, 0},
		{"a byte changed", map[string]string{rule: "id: wrap2\n", note: "a note\n"}, 1},
		{"a file added", map[string]string{rule: "id: wrap\n", note: "a note\n", "checkers/wrap-plugin/new.yml": "x\n"}, 1},
		{"a file taken away", map[string]string{rule: "id: wrap\n"}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pw := tabledProveWorld(t, before)
			got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
			if err != nil || got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 {
				t.Fatalf("the first run: %+v, %v", got, err)
			}
			files := maps.Clone(c.after)
			files[proveGrid] = read(t, pw.w, pw.root, proveGrid)
			again := tabledProveWorld(t, files)
			next, err := coreapi.Prove(t.Context(), again.ports, proveAsk(again.root, false))
			if err != nil {
				t.Fatal(err)
			}
			if next.Run != c.run || next.Kept != 1-c.run || next.Current != (c.run == 0) {
				t.Errorf("run %d, kept %d, current %v; want run %d", next.Run, next.Kept, next.Current, c.run)
			}
		})
	}
}

// TestProveOfATableRulebookRefusesACheckerWithNoFile: Risk: a cell keyed by
// no file, which no later change of the checker's code would make stale.
func TestProveOfATableRulebookRefusesACheckerWithNoFile(t *testing.T) {
	t.Parallel()
	pw := tabledProveWorld(t, nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if !errors.Is(err, coreapi.ErrNoCheckerFiles) || !strings.Contains(err.Error(), "checkers/wrap-plugin/") || got.Wrote {
		t.Errorf("wrote %v, %v; want the checker refused by name", got.Wrote, err)
	}
}

// TestProveOfATableRulebookKeysItsCellAlikeAtTheRootAndBelow: Risk: every
// proof of a rulebook at the root gone stale for nothing, or one below the
// root keyed by other files than the root's.
func TestProveOfATableRulebookKeysItsCellAlikeAtTheRootAndBelow(t *testing.T) {
	t.Parallel()
	pw := tabledProveWorld(t, map[string]string{"checkers/wrap-plugin/rule.yml": "id: wrap\n"})
	at := pw.w.Seed("/rooted", map[string]string{
		format.RulebookFile:             read(t, pw.w, pw.root, "book/"+format.RulebookFile),
		"checkers.jsonl":                read(t, pw.w, pw.root, "book/checkers.jsonl"),
		"checkers/wrap-plugin/rule.yml": "id: wrap\n",
		"pairs/go.errors.1/1/good.go":   "package x\n",
		"pairs/go.errors.1/1/bad.go":    "package x // bad\n",
	})
	pw.w.SeedRepo(at, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	ref := model.PluginRef{Name: "lint-a", Version: "1.0.0"}
	pw.w.PluginsOf().Install(string(at), ref, pw.standin)
	pw.w.SeedBundles(string(at), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle}})
	var keys []model.Digest
	for _, root := range []model.Root{pw.root, at} {
		got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(root, true))
		if err != nil || len(got.Cells) != 1 {
			t.Fatalf("the run at %s: %+v, %v", root, got, err)
		}
		keys = append(keys, got.Cells[0].Inputs)
	}
	if keys[0] != keys[1] {
		t.Errorf("below the root the cell is keyed %s, at the root %s", keys[0], keys[1])
	}
}

// cellKeyedByNoFile is a proof made where no file of the checker was listed.
func cellKeyedByNoFile(t *testing.T) (proveWorld, []model.Cell) {
	t.Helper()
	// a grid proved where no file of the checker was listed, as every table
	// rulebook's was below the root
	before := newProveWorld(t, checkerRules(), map[string]string{
		"book/checkers/wrap-plugin/checker.yaml":   checkerDeclared,
		"book/checkers/wrap-plugin/testdata/a.txt": "a case\n",
	})
	before.w.SeedSchemas("v3/checker.schema.json")
	before.ports.Tree = noChecker{before.ports.Tree}
	got, err := coreapi.Prove(t.Context(), before.ports, proveAsk(before.root, true))
	if err != nil || !got.Wrote {
		t.Fatalf("the grid to judge: %+v, %v", got, err)
	}
	return before, got.Cells
}

// TestCheckSaysACellKeyedByNoFileIsStale: Risk: a pass keyed while the
// checker was read at the wrong folder, read as current by a listing and a
// release, though prove refuses to make it.
func TestCheckSaysACellKeyedByNoFileIsStale(t *testing.T) {
	t.Parallel()
	before, _ := cellKeyedByNoFile(t)
	pw := tabledProveWorld(t, map[string]string{proveGrid: read(t, before.w, before.root, proveGrid)})
	out := proofCheck(t, pw.w, pw.root, true)
	if len(out.Proof) != 1 || !strings.Contains(out.Proof[0].Msg, "older than what it was proven on") {
		t.Errorf("proof findings %+v, want the cell said to be old", out.Proof)
	}
}

// TestAReleaseLeavesOutACellOfACheckerWithNoFile: Risk: a release that ships
// a proof prove refuses to make, also where no plugin here serves the tool and
// so nothing else of the cell's age is compared.
func TestAReleaseLeavesOutACellOfACheckerWithNoFile(t *testing.T) {
	t.Parallel()
	_, cells := cellKeyedByNoFile(t)
	for name, tool := range map[string]string{"the age compared": "lint-a", "the age not compared": "lint-b"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := tabledProveWorldServing(t, tool, nil)
			rep, err := coreapi.LoadBook(t.Context(), pw.ports, pw.root)
			if err != nil || len(rep.Findings) > 0 {
				t.Fatalf("the rulebook: %v, %+v", err, rep.Findings)
			}
			kept, stale, err := coreapi.ReleaseCells(t.Context(), pw.ports, pw.root, rep, cells)
			if err != nil || len(kept) != 0 || !stale[cells[0].Key()] {
				t.Errorf("kept %+v, stale %v, %v; want the cell stale and left out", kept, stale, err)
			}
		})
	}
}
