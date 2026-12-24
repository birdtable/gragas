package coreapi_test

import (
	"fmt"
	"maps"
	"path"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fixtureProjects is the conformance suite's two projects (S25): clean, which
// holds to fixture-base 1.2.0, and weakened, the same project after it let go.
const fixtureProjects = "../../host/assets/fixture/projects"

// fixtureToday is the date both fixture projects are checked on: after the
// weakened project's waiver and baseline fell due, and within thirty days of
// the last fetch each state file records, so the withdrawn list the file
// holds speaks without a fetch.
const fixtureToday = "2026-11-22"

// fixtureChecked is the project check of the fixture project name below its
// pin, against the base fixture as the release the pin names, with the files
// beside the pin read as CheckProjectAt reads them. The project's
// own files are its git index, all but the state file, which is this
// machine's own and so is taken at its word. The merge base with the base
// ref holds the same files but the baselines, which are the clean
// project's: the weakened project is the clean one after it let go, so a
// count above the clean one's grew. No tool config is read (the
// suite holds no plugin), so the tool rows say so, and the build is the
// engine the contract fixture's bundle names, as a build records it, which
// meets the release's engine minimum.
// A file is kept below .gragas/presets and no cache folder is set, so the row
// of the placed files says so.
func fixtureChecked(t *testing.T, name string) model.ProjectCheck {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/block.schema.json", "v3/checker.schema.json",
		"v3/rulemap.schema.json")
	book := w.Seed("/cache/fixture-base", filesBelow(t, fixtureBase))
	files := filesBelow(t, path.Join(fixtureProjects, name))
	root := w.Seed("/proj", files)
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
	if err != nil {
		t.Fatalf("the %s fixture's pin: %v", name, err)
	}
	index := maps.Clone(files)
	delete(index, ".gragas/state.json")
	base := maps.Clone(index)
	base[".gragas/baselines.json"] = filesBelow(t, path.Join(fixtureProjects, "clean"))[".gragas/baselines.json"]
	w.SeedRepo(root, porttest.Repo{Index: index,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	l := project.Loaded{Root: root, Rulebook: book, PinPath: ".gragas/pin.json", Folder: ".", Pin: pin}
	walkedPin(t, projWorld{World: w}, &l)
	a := coreapi.ProjectAsk{
		Today:         func() string { return fixtureToday },
		Readers:       coreapi.Readers{Words: coreapi.ShippedWords(), Refused: "the conformance suite holds no plugin"},
		OpenHistory:   func() (port.History, error) { return w.Ports().History, nil },
		BaseRef:       "origin/main",
		Files:         coreapi.ProjectNames{Lock: ".gragas/lock.json", Waivers: ".gragas/waivers.jsonl", Baselines: ".gragas/baselines.json", State: ".gragas/state.json"},
		WithdrawnDays: 30,
		Engine:        "v" + model.DocumentsEngine,
	}
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(a.Files)); err != nil {
		t.Fatalf("the %s fixture's files beside the pin: %v", name, err)
	}
	got, err := coreapi.CheckProjectLoaded(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatalf("the check of the %s fixture: %v", name, err)
	}
	return got
}

// listed is a check as the committed list holds it: each finding by its
// kind, where it is and its words, then each row of what was not checked.
func listed(p model.ProjectCheck) string {
	var b strings.Builder
	for _, f := range p.Findings {
		fmt.Fprintf(&b, "finding %s\t%s\t%s:%d\t%s\n", f.Kind, f.Entity, f.File, f.Line, f.Msg)
	}
	for _, n := range p.NotChecked {
		fmt.Fprintf(&b, "not checked\t%s\t%s\n", n.Tool, n.Msg)
	}
	return b.String()
}

// TestTheFixtureProjectsGiveTheirCommittedFindings: the check of each fixture
// project below its pin gives the list committed for it, a golden written
// only with -update by a person who reads the diff. The clean project is the
// control of every kind the weakened one plants: a kind the weakened list
// holds is never in the clean one, and the clean one holds no finding.
// Planted failure: the weakened project's state file names its release
// withdrawn, its waiver file holds an expired waiver, its baseline counts
// past its zero-by and above the count at the merge base; the clean one's
// do not. A kind the check learns to find in the weakened project joins its list
// and this one.
// Risk: a fixture the suite calls weakened that the check passes, or a clean
// one it finds fault with.
func TestTheFixtureProjectsGiveTheirCommittedFindings(t *testing.T) {
	t.Parallel()
	clean, weakened := fixtureChecked(t, "clean"), fixtureChecked(t, "weakened")
	configtest.Golden(t, "check-fixture-clean.golden", []byte(listed(clean)))
	configtest.Golden(t, "check-fixture-weakened.golden", []byte(listed(weakened)))
	if len(clean.Findings) != 0 {
		t.Errorf("the clean fixture project has findings:\n%s", listed(clean))
	}
	for _, k := range []model.GateKind{model.GateWithdrawn, model.GateExpiredWaiver, model.GateBaselinePastZeroBy, model.GateBaselineGrown} {
		if len(ofKind(weakened, k)) == 0 {
			t.Errorf("the weakened fixture project plants %s and the check does not find it:\n%s", k, listed(weakened))
		}
	}
}
