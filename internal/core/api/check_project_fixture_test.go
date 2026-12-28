package coreapi_test

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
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
	fetched, sum := fixtureRelease(t, w)
	files := filesBelow(t, path.Join(fixtureProjects, name))
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
	if err != nil {
		t.Fatalf("the %s fixture's pin: %v", name, err)
	}
	// each fixture project's skip is given to the pin here, one that runs in the
	// clean one and one that ended in the weakened one. The weakened one also
	// keeps a waivers file of the old kind, which check says is not read
	skip, at := skipAt("go.errors.1", "legacy", "2027-06-30"), "/proj-without"
	if name == "weakened" {
		skip, at = skipAt("go.errors.1", "old", "2026-10-01"), "/proj-with"
		files[".gragas/waivers.jsonl"] = "{}\n"
	}
	// the project holds the path the skip is in
	files[skip.In[0]+"/kept.txt"] = "kept\n"
	root := w.Seed(at, files)
	pin.Skips = []model.Skip{skip}
	index := maps.Clone(files)
	delete(index, ".gragas/state.json")
	base := maps.Clone(index)
	base[".gragas/baselines.json"] = filesBelow(t, path.Join(fixtureProjects, "clean"))[".gragas/baselines.json"]
	// the release is held to the lock's fingerprint, that of the tree fetched, on
	// both sides of the diff
	rec, err := project.ReadLockRecord(".gragas/lock.json", []byte(base[".gragas/lock.json"]))
	if err != nil {
		t.Fatalf("the %s fixture's lock: %v", name, err)
	}
	base[".gragas/lock.json"] = strings.ReplaceAll(base[".gragas/lock.json"], rec.Fingerprint, sum)
	w.SeedRepo(root, porttest.Repo{Index: index,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	pin.Publishers = []string{"alex"}
	l := project.Loaded{Root: root, Rulebook: fetched.Root, PinPath: ".gragas/pin.json", Folder: ".", Pin: pin}
	walkedPin(t, projWorld{World: w}, &l)
	a := coreapi.ProjectAsk{
		Today:         func() string { return fixtureToday },
		Readers:       coreapi.Readers{Words: coreapi.ShippedWords(), Refused: "the conformance suite holds no plugin"},
		OpenHistory:   func() (port.History, error) { return w.Ports().History, nil },
		BaseRef:       "origin/main",
		Files:         coreapi.ProjectNames{Lock: ".gragas/lock.json", Waivers: ".gragas/waivers.jsonl", Baselines: ".gragas/baselines.json", State: ".gragas/state.json"},
		WithdrawnDays: 30,
		Engine:        "v" + model.DocumentsEngine,
		Releases:      coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
	}
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(a.Files)); err != nil {
		t.Fatalf("the %s fixture's files beside the pin: %v", name, err)
	}
	// the release is held to the lock's fingerprint: that of the tree fetched
	l.Records.Lock.Fingerprint = sum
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

// fixtureRelease fetches the fixture's base into the cache as the release a
// project pins, with its parent; and gives the fingerprint of its tree. The
// base in the tree is source files, and a release holds built ones: a
// rulebook.json, where its checks' publishers are read, checkers.jsonl with
// the digest of each check's folder, and no source rule map.
func fixtureRelease(t *testing.T, w *porttest.World) (release.Fetched, string) {
	t.Helper()
	readStandIns(w)
	w.Seed(releasesCache, nil)
	fetch := func(source, version string, files map[string]string) (release.Fetched, string) {
		sum := porttest.TreeSum(files)
		w.SeedRelease(source, "v"+version, files)
		got, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
			release.Want{Source: source, Version: version, ContentHash: sum}, nil)
		if err != nil {
			t.Fatalf("Fetch %s %s: %v", source, version, err)
		}
		return got, sum
	}
	// the parent has no rule of its own, so none goes unjudged
	parent := releasedBook(t)
	parentless(&parent)
	parent.Rules, parent.Identity.Name = nil, "fixture-parent"
	parentTree, _ := parentRelease(bookText(t, parent))
	_, parentSum := fetch("https://example.com/fixture-parent.git", "0.9.0", parentTree)
	released := filesBelow(t, fixtureBase)
	maps.DeleteFunc(released, func(p, _ string) bool { return strings.HasPrefix(p, release.RuleMapDir+"/") })
	released[release.CheckerTable] = listedCheck(t, released, "wrapcheck-plugin")
	base := releasedBook(t)
	base.Identity.Extends.ContentHash = model.Digest(parentSum)
	released[format.RulebookFile] = releaseJSON(bookText(t, base))
	return fetch("https://example.com/fixture-base.git", "1.2.0", released)
}

// listedCheck is the checkers.jsonl row of the check name, whose folder of
// files is below checkers/, as a release lists it.
func listedCheck(t *testing.T, files map[string]string, name string) string {
	t.Helper()
	var code []model.File
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if in, ok := strings.CutPrefix(p, model.CheckersDir+"/"+name+"/"); ok {
			code = append(code, model.File{Path: in, Data: []byte(files[p])})
		}
	}
	sum, err := release.CodeDigest(code)
	if err != nil {
		t.Fatal(err)
	}
	return `{"name":"` + name + `","tool":"golangci-lint","publisher":"alex","licence":"Apache-2.0","digest":"` + sum + `"}` + "\n"
}
