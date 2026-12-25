package coreapi_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// namedRelease is the plan of a release one of whose checkers, read from a
// folder of its name, is madeUpName, and one of whose plugins says a note with
// the name behind a character that is escaped.
func namedRelease(t *testing.T) (*porttest.World, coreapi.ReleasePlan) {
	t.Helper()
	w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{
		"checkers.jsonl": `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n" +
			`{"name":"` + madeUpName + `","tool":"eslint","publisher":"alex","licence":"MIT","tests":"x.test.js"}` + "\n",
		"checkers/" + madeUpName + "/x.test.js": "test\n",
	})
	w.Seed(builtCheckers+"/"+madeUpName, map[string]string{"index.js": "export default {}\n"})
	w.Seed(builtCheckers, map[string]string{madeUpName + "/index.js": "export default {}\n", "wrapcheck-plugin/run.wasm": "built\n",
		"house-eslint/index.js": "export default {}\n", "house-eslint/rules/no-x.js": "export const x = 1\n"})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends = "golangci-lint", true
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf"}
	p.OnPreset = func(plugin.PresetRequest) (plugin.PresetResponse, error) {
		return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: "a\n"}}, Notes: []string{"see \u202e" + madeUpName}}, nil
	}
	ref := model.PluginRef{Name: "golangci-lint", Version: "1.0.0"}
	w.PluginsOf().Install(string(ask.Root), ref, p)
	w.SeedBundles(string(ask.Root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
	return w, plannedOf(t, w, ask)
}

// releaseUnder is plan, written to folder, as list lets it be said.
func releaseUnder(t *testing.T, plan coreapi.ReleasePlan, folder, list string) coreapi.ReleaseShown {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", list)
	out, err := coreapi.MaskRelease(w.Ports().Owned, "/names", plan, folder)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestAReleasesPlanHidesAListedNameInEachField: the folder, an owner's input, a
// file and a note that was escaped each hide a listed name and keep the words
// around it, a version is said as a word of its own, a list with none of the
// words changes nothing, and the plan the folder is written from stays as it is.
//
// Risk: one field of the document left as it was made, a name an escape has
// joined to another letter, and a release written at a masked path. Planted: each
// field not masked, the note masked once it is made, and the plan's own slices
// written over.
func TestAReleasesPlanHidesAListedNameInEachField(t *testing.T) {
	t.Parallel()
	w, plan := namedRelease(t)
	const folder, note = "/out/" + madeUpName + "/1.2.0", `golangci-lint says: see \u202e` + madeUpName
	if !slices.Contains(plan.Told, note) {
		t.Fatalf("the plan is told %q, want %q among it", plan.Told, note)
	}
	at := slices.IndexFunc(plan.Inputs, func(in coreapi.ReleaseInput) bool { return strings.Contains(in.At, madeUpName) })
	if at < 0 {
		t.Fatalf("the owner's inputs are %+v, with none of the name", plan.Inputs)
	}
	got := releaseUnder(t, plan, folder, hashOf(madeUpName))
	doc := got.Plan.ReportOf(got.Folder)
	if in := doc.Inputs[at]; in.At != "checkers/<name>/" || in.From != "/built/<name>" || !strings.HasPrefix(in.Digest, "t2:") {
		t.Errorf("the input is said as %+v", in)
	}
	if doc.Folder != "/out/<name>/1.2.0" || !slices.Contains(doc.Files, "checkers/<name>/index.js") || !slices.Contains(doc.Files, "rulebook.json") {
		t.Errorf("the folder is said as %s, and its files as %q", doc.Folder, doc.Files)
	}
	if !slices.Contains(got.Plan.Told, "golangci-lint says: <name>") || len(got.Plan.Told) != len(plan.Told) {
		t.Errorf("the release is told %q", got.Plan.Told)
	}
	if got.Path("a/"+madeUpName) != "a/<name>" {
		t.Error("a file's path is not said as the list has it")
	}
	after := plan
	after.Previous, after.Identity = madeUpName, "book/"+madeUpName
	if s := releaseUnder(t, after, folder, hashOf(madeUpName)).Plan; s.Previous != "<name>" || s.Identity != "book/<name>" {
		t.Errorf("the release before is said as %s, and the file of the version as %s", s.Previous, s.Identity)
	}
	if v := releaseUnder(t, plan, folder, hashOf("1 2 0")); v.Plan.Version != "<name>" || v.Folder != "/out/"+madeUpName+"/<name>" {
		t.Errorf("the version is said as %s, in %s", v.Plan.Version, v.Folder)
	}
	if same := releaseUnder(t, plan, folder, otherHash()); !reflect.DeepEqual(same.Plan.ReportOf(same.Folder), plan.ReportOf(folder)) || !slices.Equal(same.Plan.Told, plan.Told) {
		t.Errorf("a list with none of its words says %+v", same.Plan.ReportOf(same.Folder))
	}
	if in := plan.Inputs[at]; in.At != "checkers/"+madeUpName+"/" || in.From != builtCheckers+"/"+madeUpName {
		t.Errorf("the plan's own input is %+v once it is said", in)
	}
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan); err != nil {
		t.Fatalf("the plan that was said is written: %v", err)
	}
	if _, err := w.Ports().Tree.Stat(model.Root(releaseOut), plan.Version+"/checkers/"+madeUpName+"/index.js"); err != nil {
		t.Errorf("the checker is not written under its own name: %v", err)
	}
}

// TestAReleasesPlanIsNotSaidUnderAListThatCannotBeRead: a list with a line that
// is no pattern, and one whose read fails, leave nothing to show and are not
// ready. Risk: a plan as it was made where nothing could be hidden. Planted: the
// plan given back beside the error, and the error of the read as it is.
func TestAReleasesPlanIsNotSaidUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", "(\n")
	owned := w.Ports().Owned
	for name, of := range map[string]port.Owned{"a line that is no pattern": owned, "a read that fails": failingOwned{owned}} {
		got, err := coreapi.MaskRelease(of, "/names", coreapi.ReleasePlan{Version: "1.0.0", Told: []string{madeUpName}}, "/out/1.0.0")
		if !reflect.DeepEqual(got, coreapi.ReleaseShown{}) || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(coreapi.Reason(err), "the names file") {
			t.Errorf("%s: %+v, %v; want nothing to show, and not ready for the list", name, got, err)
		}
	}
}
