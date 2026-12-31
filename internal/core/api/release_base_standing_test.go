package coreapi_test

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// baseOfACheck is a release whose must rule go.errors.1 is bound at error to a
// check of its own, tested on the versions of lint-a given, with a pass under
// each version of proven.
func baseOfACheck(t *testing.T, tested, proven []string) map[string]string {
	t.Helper()
	var set []model.Version
	for _, v := range tested {
		set = append(set, model.Version{Name: "lint-a", Version: v})
	}
	// a release states the oldest engine that reads it, tools or none
	base := proveBookValue(testedAs(set...), boundAs(func(b *model.Binding) { b.Checker = "theirs" }))
	base.Identity.Name, base.Identity.Version = "company", "0.9.0"
	released := porttest.BookFiles(base)
	released["pairs/go.errors.1/1/good.go"] = "package x\n"
	released["pairs/go.errors.1/1/bad.go"] = "package x // bad\n"
	released["checkers.jsonl"] = `{"name":"theirs","tool":"lint-a","publisher":"them","licence":"MIT","digest":"sha256:d6f9099afce03d8289e54c861fb1a2e5faefef4edc20ef1bd5f415b12742ba0b"}` + "\n"
	released["checkers/theirs/index.js"] = "export default []\n"
	if len(proven) > 0 {
		var cells []model.Cell
		b := base.Rules[0].Bindings[0]
		for _, v := range proven {
			cells = append(cells, model.Cell{Binding: proof.BindingText(b.Ref("go.errors.1")), ToolVersion: v, Rung: int(b.Rung), Result: model.TruthPass, Level: model.RunPair})
		}
		data, err := contract.EncodeGrid(model.ProofGrid{Cells: cells})
		if err != nil {
			t.Fatal(err)
		}
		released["proof.json"], released["proof/grid.json"] = string(data), string(data)
	}
	return released
}

// overTheBase is a world whose rulebook, with no rule of its own and the own
// tested set of edit, stands on the release base.
func overTheBase(t *testing.T, base map[string]string, edit func(*model.Book), more ...map[string]string) (proveWorld, coreapi.Releases) {
	t.Helper()
	var on model.RulebookIdentity
	var head struct{ Name, Version string }
	if err := json.Unmarshal([]byte(base["rulebook.json"]), &head); err != nil {
		t.Fatal(err)
	}
	on.Name, on.Version = head.Name, head.Version
	own := proveBookValue(func(b *model.Book) { b.Rules = nil }, edit)
	// each rulebook of a chain has a name of its own
	own.Identity.Name = "over-" + on.Name
	files := map[string]string{}
	for name, text := range porttest.BookFiles(own) {
		files["book/"+name] = text
	}
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], "{", `{"base":{"name":"`+on.Name+`","version":"`+on.Version+`","source":"`+
		fixtureParent+`","publishers":["them"],"fingerprint":"`+porttest.TreeSum(base)+`"},`, 1)
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], `"0.1.0"`, `"0.13.0"`, 1)
	for _, m := range more {
		maps.Copy(files, m)
	}
	pw := proveWorldOver(t, "lint-a", "1.0.0", maps.Clone(files))
	// a base that was itself released over a base holds a changelog and more
	pw.w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	pw.w.Seed(releasesCache, nil)
	pw.w.SeedRelease(fixtureParent, "v"+on.Version, base)
	pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{{Name: "lint-a", Version: "1.0.0"}: {Locked: proveBundle, Read: proveBundle}})
	return pw, coreapi.Releases{Cache: releasesCache, Fetch: true, Contracts: pw.ports.Schema}
}

// releasedOver plans the release over base and gives the standing of each
// rule in it, and its files by path.
func releasedOver(t *testing.T, base map[string]string, edit func(*model.Book), more ...map[string]string) (map[model.RuleID]model.Standing, map[string]string) {
	t.Helper()
	pw, releases := overTheBase(t, base, edit, more...)
	plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(plan.Refused) > 0 {
		t.Fatalf("refused: %+v", plan.Refused)
	}
	held := map[model.RuleID]model.Standing{}
	for _, h := range plan.Bundle.Held {
		held[h.Rule] = h.Standing
	}
	files := map[string]string{}
	for _, f := range plan.Files {
		files[f.Path] = string(f.Data)
	}
	return held, files
}

// standingAsRead is the standing of go.errors.1 to whoever reads the released
// files, as a project that follows the release does.
func standingAsRead(t *testing.T, files map[string]string) model.Truth {
	t.Helper()
	w := tableWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json")...)
	seedGridAssets(t, w)
	root := w.Seed("/held", files)
	p := w.Ports()
	book, err := coreapi.ReadReleased(t.Context(), p, root)
	if err != nil {
		t.Fatalf("load the release: %v", err)
	}
	grid, err := contract.ReadGrid([]byte(files["proof.json"]), contract.Schemas{Check: p.Schema, Files: p.Assets})
	if err != nil {
		t.Fatalf("read its grid: %v", err)
	}
	for _, r := range book.Rules {
		if r.ID == "go.errors.1" {
			return proof.Truths(book, grid.Cells)[r.Bindings[0].Ref(r.ID)]
		}
	}
	t.Fatal("no go.errors.1")
	return ""
}

// TestACheckOfTheBaseIsHeldAsTheBaseProvedItUnderAnyOwnTestedSet: a must rule
// on a check of the base is enforced where the base proved it on every version
// it was tested on, whatever the rulebook's own tested set says, in the second
// layer and in the third; and not enforced where the base didn't.
// Risk: a rulebook with a tested set of its own loses every rule of its base's
// checks, or holds one the base never proved.
func TestACheckOfTheBaseIsHeldAsTheBaseProvedItUnderAnyOwnTestedSet(t *testing.T) {
	t.Parallel()
	ownSets := map[string]func(*model.Book){
		"no own set":           testedAs(),
		"another version":      testedAs(model.Version{Name: "lint-a", Version: "1.0.0"}),
		"an own set, not lint": testedAs(model.Version{Name: "lint-b", Version: "1.0.0"}),
	}
	for name, c := range map[string]struct {
		tested, proven []string
		held           bool
	}{
		"proven there":                  {tested: []string{"2.5.0"}, proven: []string{"2.5.0"}, held: true},
		"proven there, no tested set":   {proven: []string{"2.5.0"}, held: true},
		"not proven there":              {tested: []string{"2.5.0"}},
		"proven on one of two versions": {tested: []string{"2.4.0", "2.5.0"}, proven: []string{"2.5.0"}},
	} {
		for set, edit := range ownSets {
			t.Run(name+", "+set, func(t *testing.T) {
				t.Parallel()
				held, files := releasedOver(t, baseOfACheck(t, c.tested, c.proven), edit)
				second := held["go.errors.1"]
				if got := second == model.StandingEnforced; got != c.held {
					t.Errorf("in the second layer it is %s", second)
				}
				if got := standingAsRead(t, files) == model.TruthPass; got != c.held {
					t.Errorf("read from the release it is %q", standingAsRead(t, files))
				}
				files = maps.Clone(files)
				next, _ := releasedOver(t, files, edit)
				third := next["go.errors.1"]
				if got := third == model.StandingEnforced; got != c.held {
					t.Errorf("in the third layer it is %s", third)
				}
			})
		}
	}
}

// TestProveLeavesTheChecksOfABaseToTheBase: prove of a rulebook on a base,
// with a tested set of its own, asks nothing of a binding on a check of the
// base, and says where its proof comes from.
// Risk: prove never ends done, and asks for a proof it refuses to make.
func TestProveLeavesTheChecksOfABaseToTheBase(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*model.Book){
		"another version": testedAs(model.Version{Name: "lint-a", Version: "1.0.0"}),
		"not lint":        testedAs(model.Version{Name: "lint-b", Version: "1.0.0"}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw, releases := overTheBase(t, baseOfACheck(t, []string{"2.5.0"}, []string{"2.5.0"}), edit)
			ask := proveAsk(pw.root, true)
			ask.Releases = releases
			got, err := coreapi.Prove(t.Context(), pw.ports, ask)
			if err != nil {
				t.Fatal(err)
			}
			if got.Word != model.Done || len(got.Findings) > 0 || len(got.Cells) > 0 {
				t.Errorf("got %s %q, findings %+v, cells %+v", got.Word, got.Why, got.Findings, got.Cells)
			}
			if said := strings.Join(got.Unconfigured, "\n"); !strings.Contains(said, "go.errors.1 (lint-a wrap-errors): its check is a base's") {
				t.Errorf("said %q", said)
			}
		})
	}
}

// TestACellWrittenByHandProvesNoCheckOfABase: a pass the rulebook's own grid
// holds for a binding on a check of the base proves nothing, where the base
// proved nothing or failed it. Risk: a release holds a rule no code proved.
func TestACellWrittenByHandProvesNoCheckOfABase(t *testing.T) {
	t.Parallel()
	b := proveBookValue().Rules[0].Bindings[0]
	b.Checker = "theirs"
	hand, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{Binding: proof.BindingText(b.Ref("go.errors.1")), ToolVersion: "1.0.0", Result: model.TruthPass, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	held, _ := releasedOver(t, baseOfACheck(t, nil, nil), testedAs(model.Version{Name: "lint-a", Version: "1.0.0"}),
		map[string]string{"book/proof/grid.json": string(hand)})
	if second := held["go.errors.1"]; second == model.StandingEnforced {
		t.Errorf("held by a cell written by hand: %s", second)
	}
}

// TestProveStillJudgesTheOwnBindingsOfARulebookOverABase: beside a check of
// its base, a binding of the rulebook's own is judged by its own tested set:
// prove ends done where it passes and on findings where it fails, and with no
// proof of it no release holds it.
// Risk: the mend for a base's checks lets a rulebook's own go unproven.
func TestProveStillJudgesTheOwnBindingsOfARulebookOverABase(t *testing.T) {
	t.Parallel()
	ownRule := func(b *model.Book) {
		r := proveBookValue().Rules[0]
		r.ID = "go.errors.3"
		b.Rules = []model.Rule{r}
		testedAs(model.Version{Name: "lint-a", Version: "2.5.0"})(b)
	}
	cases := map[string]string{"book/pairs/go.errors.3/1/good.go": "package x\n", "book/pairs/go.errors.3/1/bad.go": "package x // bad\n"}
	base := func(t *testing.T) map[string]string {
		t.Helper()
		return baseOfACheck(t, []string{"2.4.0"}, []string{"2.4.0"})
	}
	for name, c := range map[string]struct {
		bad  string
		word model.Word
	}{
		"its case passes": {bad: "errors.go:1:wrap-errors:wrap the error\n", word: model.Done},
		"its case fails":  {word: model.Findings},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw, releases := overTheBase(t, base(t), ownRule, cases)
			pw.steps.bad = c.bad
			ask := proveAsk(pw.root, true)
			ask.Releases = releases
			got, err := coreapi.Prove(t.Context(), pw.ports, ask)
			if err != nil {
				t.Fatal(err)
			}
			if got.Word != c.word || len(got.Cells) != 1 {
				t.Errorf("got %s %q, cells %+v", got.Word, got.Why, got.Cells)
			}
		})
	}
	t.Run("not proven at all", func(t *testing.T) {
		t.Parallel()
		held, _ := releasedOver(t, base(t), ownRule, cases)
		if held["go.errors.3"] == model.StandingEnforced || held["go.errors.1"] != model.StandingEnforced {
			t.Errorf("held: %v, want the base's rule enforced and the own one not", held)
		}
	})
}

// releaseRead is the book and the grid of a release's files, as an entry of a
// pin is read.
func releaseRead(t *testing.T, files map[string]string) (model.Book, []model.Cell) {
	t.Helper()
	w := tableWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	seedGridAssets(t, w)
	root := w.Seed("/held", files)
	p := w.Ports()
	book, err := coreapi.ReadReleased(t.Context(), p, root)
	if err != nil {
		t.Fatalf("load the release: %v", err)
	}
	var grid model.ProofGrid
	if data := files["proof.json"]; data != "" {
		if grid, err = contract.ReadGrid([]byte(data), contract.Schemas{Check: p.Schema, Files: p.Assets}); err != nil {
			t.Fatalf("read its grid: %v", err)
		}
	}
	return book, grid.Cells
}

// TestABaseAndARulebookOverItHaveTheBasesRuleOnce: a project that pins both,
// in either order, has a rule on a check of the base once, held where the base
// proved it. Risk: the rule is counted and judged twice, and a line on its id
// leaves the other in force.
func TestABaseAndARulebookOverItHaveTheBasesRuleOnce(t *testing.T) {
	t.Parallel()
	for name, proven := range map[string][]string{"proven there": {"2.5.0"}, "not proven there": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := baseOfACheck(t, []string{"2.5.0"}, proven)
			_, over := releasedOver(t, base, testedAs(model.Version{Name: "lint-a", Version: "1.0.0"}))
			baseBook, baseCells := releaseRead(t, base)
			overBook, overCells := releaseRead(t, over)
			entries := []link.NamedBook{{Name: "company", Book: baseBook}, {Name: "over-company", Book: overBook}}
			cells := [][]model.Cell{baseCells, overCells}
			for first := range entries {
				got, err := link.Join([]link.NamedBook{entries[first], entries[1-first]})
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Rules) != len(baseBook.Rules) || got.Rules[0].ID != "go.errors.1" {
					t.Fatalf("%s first: %d rules, want the base's %d once each", entries[first].Name, len(got.Rules), len(baseBook.Rules))
				}
				truth := proof.Truths(got, cells[first])[got.Rules[0].Bindings[0].Ref(got.Rules[0].ID)]
				if (truth == model.TruthPass) != (len(proven) > 0) {
					t.Errorf("%s first: the binding is %q", entries[first].Name, truth)
				}
			}
		})
	}
}
