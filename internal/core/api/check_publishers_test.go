package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// heldTo is a project on release 0.9.0 with the check no-loops by @oak, whose
// pin names recorded.
type heldTo struct {
	recorded []string
	// next are the checks of release 1.0.0, which the pin names by hand while
	// the lock holds 0.9.0; nil leaves the pin at the lock's release.
	next []bookCheck
	// unfetched leaves release 1.0.0 out of the releases cache.
	unfetched bool
	// spoil changes the files of release 1.0.0 before the pin's hash is taken.
	spoil func(map[string]string)
	// names is the private names list, "" for none.
	names string
	// waived gives the project a waiver over the pin's file.
	waived bool
}

// project is the project and what a check of it is asked.
func (h heldTo) project(t *testing.T, publisher string) (*porttest.World, model.Root, coreapi.ProjectAsk) {
	t.Helper()
	w, root := setUp(t, bookCheck{name: "no-loops", publisher: publisher, text: "a"})
	files := heldFiles(t, w, root)
	files[".git"] = "gitdir: elsewhere\n"
	pin := pinTaking(files[pinFile], h.recorded...)
	if h.next != nil {
		book := followedBook(t)
		book.Identity.Version = "1.0.0"
		tree, _ := parentRelease(bookText(t, book))
		tree = withChecks(t, tree, h.next...)
		if h.spoil != nil {
			h.spoil(tree)
		}
		hash := w.SeedAnnotatedRelease(bookFrom, "v1.0.0", "fixture-parent", tree)
		want := release.Want{Source: bookFrom, Version: "1.0.0", ContentHash: hash}
		if !h.unfetched {
			if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, want, nil); err != nil {
				t.Fatal(err)
			}
		}
		was, err := project.ParsePin(w.Ports().FileNames, pinFile, []byte(pin))
		if err != nil {
			t.Fatal(err)
		}
		pin = strings.NewReplacer(was.ContentHash, hash, `"version":"0.9.0"`, `"version":"1.0.0"`).Replace(pin)
	}
	files[pinFile] = pin
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: lockPath},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
	if h.waived {
		row := strings.ReplaceAll(waiverRow("w-1", "active", "2027-06-01", ""), waiverPath, pinFile)
		files[waiversFile] = jsonLine("format: 1\n" + strings.ReplaceAll(strings.TrimPrefix(row, "  - "), "\n    ", "\n"))
		ask.Files.Waivers = waiversFile
	}
	if h.names != "" {
		w.SeedOutside("/names", h.names)
		ask.NamesFile = "/names"
	}
	return w, w.Seed(string(root), files), ask
}

// TestCheckAndStatusNameACheckNobodySaidYesTo: for each check of the release by
// a publisher the pin doesn't name, check has a finding that ends the run
// whatever it is told to fail on, and status a warning, both with the line that
// says yes. A waiver doesn't cover it. Risk: a pin moved by hand or by a bot
// brings a stranger's code, and the project's own check stays green.
func TestCheckAndStatusNameACheckNobodySaidYesTo(t *testing.T) {
	t.Parallel()
	oak, birch := bookCheck{name: "no-loops", publisher: "@oak", text: "a"}, bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	given := oak
	given.publisher = "birch"
	elsewhere := birch
	elsewhere.from = "globex"
	const unsaid = ", and this project has not said yes to that"
	for name, c := range map[string]struct {
		h             heldTo
		publisher     string // of 0.9.0's check, "" for @oak
		finding       string // what check says, "" for no finding
		warning, next string // what status says, "" for no warning; the way on of both
	}{
		"named by the pin": {h: heldTo{recorded: []string{"@oak"}}},
		"a pin that names none": {finding: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid,
			warning: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid, next: "gragas init --publisher @oak --apply"},
		"a pin that names another": {h: heldTo{recorded: []string{"birch"}}, finding: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid,
			warning: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid, next: "gragas init --publisher @oak --apply"},
		"a waiver over the pin": {h: heldTo{waived: true}, finding: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid,
			warning: "release 0.9.0 of fixture-parent has the check no-loops by @oak" + unsaid, next: "gragas init --publisher @oak --apply"},
		"a listed publisher": {h: heldTo{names: madeUpHash()}, publisher: madeUpName, finding: "release 0.9.0 of fixture-parent has the check no-loops by <name>" + unsaid,
			warning: "release 0.9.0 of fixture-parent has the check no-loops by <name>" + unsaid, next: "say yes with --publisher and each name it asks for"},
		"a pin moved by hand": {h: heldTo{recorded: []string{"@oak"}, next: []bookCheck{oak, birch}},
			finding: "release 1.0.0 of fixture-parent has the check no-dots by birch" + unsaid,
			warning: "release 1.0.0 of fixture-parent has the check no-dots by birch" + unsaid, next: "gragas upgrade --publisher birch --apply"},
		"a pin moved by hand to a check of another rulebook": {h: heldTo{recorded: []string{"@oak"}, next: []bookCheck{oak, elsewhere}},
			finding: "release 1.0.0 of fixture-parent has the check no-dots by birch, from rulebook globex" + unsaid,
			warning: "release 1.0.0 of fixture-parent has the check no-dots by birch, from rulebook globex" + unsaid, next: "gragas upgrade --publisher birch --apply"},
		// status holds no release beside the pin's, so it can't say who the check was by
		"a pin moved by hand, from one named publisher to another": {h: heldTo{recorded: []string{"@oak", "birch"}, next: []bookCheck{given}},
			finding: "release 1.0.0 of fixture-parent has the check no-loops by birch" + unsaid, next: "gragas upgrade --publisher birch --apply"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			publisher := c.publisher
			if publisher == "" {
				publisher = "@oak"
			}
			w, root, ask := c.h.project(t, publisher)
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			got = coreapi.MaskedProject(got)
			found := ofKind(got, model.GateCheckPublisher)
			if (len(found) == 1) != (c.finding != "") || len(found) > 1 || endsRun(got) != (c.finding != "") {
				t.Fatalf("check found %+v and ends the run: %v; want one: %v", found, endsRun(got), c.finding != "")
			}
			if len(found) == 1 && (!strings.Contains(found[0].Msg, c.finding) || !strings.Contains(found[0].Fix, c.next) || found[0].File != pinFile) {
				t.Errorf("check says %q in %s, with %q; want %q with %q", found[0].Msg, found[0].File, found[0].Fix, c.finding, c.next)
			}
			status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(root), pinFile,
				coreapi.StatusAsk{Engine: "v1.0.0", Files: ask.Files, Releases: ask.Releases, Contracts: w.Ports().Schema, NamesFile: ask.NamesFile})
			if err != nil {
				t.Fatal(err)
			}
			var warned []string
			for _, s := range status.Warnings {
				if s.Kind == model.WarnPublisher {
					warned = append(warned, s.Msg)
				}
			}
			if (len(warned) == 1) != (c.warning != "") || len(warned) > 1 {
				t.Fatalf("status warns %q, want one: %v", warned, c.warning != "")
			}
			if len(warned) == 1 && (!strings.HasPrefix(warned[0], c.warning) || !strings.Contains(warned[0], c.next)) {
				t.Errorf("status warns %q, want %q with %q", warned[0], c.warning, c.next)
			}
		})
	}
}
