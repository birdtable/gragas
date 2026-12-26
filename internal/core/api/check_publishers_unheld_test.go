package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckEndsOnAPinMovedToAReleaseThatIsNotRead: with the pin moved by hand
// to a release the cache does not hold, check reads the lock's release and ends
// on a finding that names the pin's one and the line that fetches it.
// Risk: a pull request that moves the pin to a stranger's code is green where
// only the lock's release was fetched.
func TestCheckEndsOnAPinMovedToAReleaseThatIsNotRead(t *testing.T) {
	t.Parallel()
	h := heldTo{recorded: []string{"@oak"}, next: []bookCheck{{name: "no-dots", publisher: "birch", text: "b"}}, unfetched: true}
	w, root, ask := h.project(t, "@oak")
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	found := ofKind(got, model.GateCheckPublisher)
	if len(found) != 1 || !endsRun(got) || !strings.Contains(found[0].Msg, "release 1.0.0 of fixture-parent") || !strings.Contains(found[0].Fix, "gragas fetch --apply") {
		t.Fatalf("check says %+v, want a finding that ends it, naming release 1.0.0 and the fetch", found)
	}
}

// TestCheckFindsAReleaseThePinNamesThatItCannotRead: the cache holds the
// release the pin was moved to by hand, at the pin's hash, and its checks
// disagree with their table, so check says they were not held to the
// publishers, and that ends the run.
// Risk: a release with a spoilt table is green on the lock's checks.
func TestCheckFindsAReleaseThePinNamesThatItCannotRead(t *testing.T) {
	t.Parallel()
	for name, spoil := range disagreements() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := heldTo{recorded: []string{"@oak"}, next: []bookCheck{{name: "no-dots", publisher: "birch", text: "b"}}, spoil: spoil}
			w, root, ask := h.project(t, "@oak")
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			found := slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool { return f.Kind != model.GateCheckPublisher })
			if len(found) != 1 || !endsRun(got) || found[0].File != pinFile || !strings.Contains(found[0].Fix, "gragas upgrade") ||
				!strings.Contains(found[0].Msg, "release 1.0.0 of fixture-parent") || !strings.Contains(found[0].Msg, "could not be read") {
				t.Errorf("check says %+v", found)
			}
		})
	}
}

// endsRun is whether a finding of got ends the run.
func endsRun(got model.ProjectCheck) bool {
	return slices.ContainsFunc(got.Findings, model.GateFinding.Fails)
}

// TestChecksThatGiveNoTableAreSaidToBeUnheld: a release that holds checks and no
// rulebook.json is a finding that ends the run, whoever the pin names, and a
// folder that holds checks a row; status warns of both, and neither says
// anything of a rulebook with no checks.
// Risk: a release leaves out one file, and its checks pass with no word.
func TestChecksThatGiveNoTableAreSaidToBeUnheld(t *testing.T) {
	t.Parallel()
	files := func(names ...string) map[string]string {
		out := map[string]string{"README.md": "00"}
		for _, n := range names {
			out[n] = "00"
		}
		return out
	}
	const release, folder = "the release holds no rulebook.json", "the pin names a folder"
	for name, c := range map[string]struct {
		version    string
		publishers []string
		files      map[string]string
		says       string // "" for no word
	}{
		"a release with a check":            {version: "1.0.0", files: files("checkers/no-loops/index.js"), says: release},
		"with its publisher in the pin":     {version: "1.0.0", publishers: []string{"@oak"}, files: files("checkers/no-loops/index.js"), says: release},
		"a release with the table alone":    {version: "1.0.0", files: files("checkers.jsonl"), says: release},
		"a folder of checks spelled anew":   {version: "1.0.0", files: files("Checkers/no-loops/index.js"), says: release},
		"a release whose files aren't told": {version: "1.0.0", says: release},
		"a release with no check":           {version: "1.0.0", files: files("rules/checkers/a.yaml")},
		"a folder with a check":             {files: files("checkers/no-loops/index.js"), says: folder},
		"a folder with no check":            {files: files()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			l := project.Loaded{PinPath: pinFile, Rulebook: w.Seed("/book", c.files), Sum: model.TreeSum{Files: c.files},
				Pin: model.Pin{Rulebook: "example", Version: c.version, Publishers: c.publishers}}
			got, warned := coreapi.UnheldPublishers(w.Ports().Tree, l)
			ends := c.says == release
			if endsRun(got) != ends || (len(ofKind(got, model.GateCheckPublisher)) == 1) != ends || (len(got.NotChecked) == 1) != (c.says == folder) {
				t.Fatalf("check says %+v; want %q", got, c.says)
			}
			if (len(warned) == 1) != (c.says != "") {
				t.Fatalf("status warns %+v; want %q", warned, c.says)
			}
			if c.says == "" {
				return
			}
			said := warned[0].Msg
			for _, f := range got.Findings {
				said += "\n" + f.Msg
				if f.Fix != "take a newer release of example, or ask its maintainer for one (the release notes of gragas say how a project on an older one is moved)" {
					t.Errorf("the way on is %q", f.Fix)
				}
			}
			for _, n := range got.NotChecked {
				said += "\n" + n.Msg
			}
			if strings.Count(said, c.says) != 2 {
				t.Errorf("check and status say:\n%s\nwant %q of both", said, c.says)
			}
		})
	}
}
