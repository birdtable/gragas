package coreapi

import (
	"os"
	"path"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestStatusAndTheListNameTheLayer: status's row of a rule left out names the
// package that lifts it, or whose line it is, and the list's difference does
// the same. Planted failures: a row or a difference says nothing.
func TestStatusAndTheListNameTheLayer(t *testing.T) {
	t.Parallel()
	const dir = "../../host/assets/contract/schema/v3"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		schemas[contract.SchemaDir+"/v3/"+e.Name()] = string(b)
	}
	files := ProjectNames{Holds: ".gragas/holds.json", Lock: ".gragas/lock.json"}
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/document-holds.schema.json")
	w.SeedAssets(schemas)
	root := w.Seed("proj", map[string]string{".gragas/pin.json": "{}\n", ".gragas/lock.json": "{}\n"})
	p := w.Ports()
	skips := []model.Skip{
		{Rule: "go.errors.1", Except: []string{"web"}},
		{Rule: "go.errors.1", Lift: true, Package: "web", In: []string{"web"}},
		{Rule: "go.errors.2", Package: "web", In: []string{"web"}},
		{Rule: "go.errors.3"},
	}
	l := project.Loaded{Root: root, PinPath: ".gragas/pin.json",
		Pin: model.Pin{Rulebook: "fixture-base", Version: "1.2.0", Skips: skips}}
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1"}, {ID: "go.errors.2"}, {ID: "go.errors.3"}}}
	record := model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0",
		Open: []model.OpenRuleRecord{}, Waivers: []model.WaivedRule{},
		LeftOut: []model.LeftOutRule{{Rule: "go.errors.1", Path: "."}, {Rule: "go.errors.2", Path: "web"}, {Rule: "go.errors.3", Path: "."}}}
	if err := writeHolds(p, l, files, record, newHeldInputs(p, l, files)); err != nil {
		t.Fatal(err)
	}
	got := statusHolds(p, l, files, p.Schema, book, asIs)
	if got.Counts == nil || len(got.Counts.LeftOut) != 3 {
		t.Fatalf("got %+v", got)
	}
	for i, want := range []string{"lifted in web", "package web", ""} {
		if note := got.Counts.LeftOut[i].Note; note != want {
			t.Errorf("row %d is noted %q, want %q", i, note, want)
		}
	}
	from := holdsFrom{date: "2027-01-01", mask: asIs}
	for id, want := range map[model.RuleID][2]string{"go.errors.1": {"", "web"}, "go.errors.2": {"web", ""}} {
		d := differencesOn(id, skips, from)
		if len(d) != 1 || d[0].Package != want[0] || d[0].Lifted != want[1] {
			t.Errorf("%s: the list's differences %+v, want package %q and lifted %q", id, d, want[0], want[1])
		}
	}
}
