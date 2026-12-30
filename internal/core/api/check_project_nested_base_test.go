package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const nestedPinFile = "x/.gragas/pin.json"

// nestedSince is nestedProject with x's pin in the tree, whose merge base is
// the same tree changed by atBase; with atBase nil there is no commit in common.
func nestedSince(t *testing.T, manifest string, atBase func(*porttest.Rev)) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	w, l := nestedProject(t, manifest, map[string]string{nestedPinFile: nestedPin})
	index := map[string]string{
		".gragas/pin.json": nestedPin, "Taskfile.yml": taskfileGated, nestedPinFile: nestedPin,
		"x/.gragas/manifest.json": jsonLine(manifest), "x/Taskfile.yml": taskfileWith,
	}
	repo := porttest.Repo{Index: index, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
	if atBase != nil {
		was := porttest.Rev{Commit: "c0", Files: maps.Clone(index), Links: map[string]string{}}
		atBase(&was)
		repo.Bases[[2]string{"origin/main", "HEAD"}] = "c0"
		repo.Heads = map[string]porttest.Rev{"base": was}
	}
	w.SeedRepo(w.root, repo)
	a := packages()
	a.BaseRef = "origin/main"
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	return w, l, a
}

// TestAPinTheChangeAddsTakesNoFolderOutOfTheCheck: a folder is a project of its
// own by the pin it had at the merge base; one that has none there is judged as
// if the pin were not there, and a line says so.
// Risk: a folder is left to a pin the base branch does not have.
func TestAPinTheChangeAddsTakesNoFolderOutOfTheCheck(t *testing.T) {
	t.Parallel()
	const isNew, unasked = "x: its pin is new since the merge base", "whether the pin of x is new since the merge base was not checked"
	for name, c := range map[string]struct {
		atBase func(*porttest.Rev)
		judged bool
		says   string
	}{
		"added by the change": {func(r *porttest.Rev) { delete(r.Files, nestedPinFile) }, true, isNew},
		"a link at the base": {func(r *porttest.Rev) {
			delete(r.Files, nestedPinFile)
			r.Links[nestedPinFile] = "../../.gragas/pin.json"
		}, true, isNew},
		"no pin at the base":          {func(r *porttest.Rev) { r.Files[nestedPinFile] = "nope\n" }, true, isNew},
		"there at the base":           {func(*porttest.Rev) {}, false, nestedOwnRow},
		"of the old form at the base": {func(r *porttest.Rev) { r.Files[nestedPinFile] = oldNestedPin }, false, nestedOwnRow},
		"no merge base to ask":        {nil, false, unasked},
	} {
		w, l, a := nestedSince(t, "format: 1\nparts: [go]\n", c.atBase)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f := ofKind(got, model.GateToolConfig); (len(f) == 1) != c.judged || len(got.Nested) == 0 != c.judged {
			t.Errorf("%s: findings = %+v, nested = %q, want x judged: %v", name, f, got.Nested, c.judged)
		}
		if !slices.ContainsFunc(messages(got), func(m string) bool { return strings.HasPrefix(m, c.says) }) {
			t.Errorf("%s: not checked = %q, want a row that starts %q", name, messages(got), c.says)
		}
		if said := slices.Contains(messages(got), nestedOwnRow); said == c.judged {
			t.Errorf("%s: x said to be a project of its own: %v", name, said)
		}
	}
}

// TestAnAddedPinBesideAWiderManifestSaysTheWayOut: the manifest of the folder is
// held to the outer pin again. Risk: a project that adds a nested one is told
// that a manifest is wrong, and not that its pin has to be there first.
func TestAnAddedPinBesideAWiderManifestSaysTheWayOut(t *testing.T) {
	t.Parallel()
	w, l, a := nestedSince(t, "format: 1\nparts: [go, ts]\n", func(r *porttest.Rev) { delete(r.Files, nestedPinFile) })
	_, err := checkIn(t, w, l, a)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "x/.gragas/manifest.json") || !strings.Contains(err.Error(), "its pin is new since the merge base") {
		t.Fatalf("err = %v, want not ready naming x's manifest and its new pin", err)
	}
}

// TestAMergeBaseThatFailsBesideANestedPinEndsNotReady. Risk: a read that failed
// is said nowhere.
func TestAMergeBaseThatFailsBesideANestedPinEndsNotReady(t *testing.T) {
	t.Parallel()
	w, l, a := nestedSince(t, "format: 1\nparts: [go]\n", func(*porttest.Rev) {})
	a.OpenHistory = func() (port.History, error) { return unreadBase{w.Ports().History}, nil }
	if _, err := checkIn(t, w, l, a); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "git failed") {
		t.Fatalf("err = %v, want not ready saying that git failed", err)
	}
}

// TestExplainOverAMergeBaseThatFailsEndsNotReady: explain lists the project's
// packages, for which it asks the merge base as check does, for a rule and for a
// path.
// Planted failure: the error is given back as it is.
// Risk: explain says it failed, as over a fault of its own, where git did.
func TestExplainOverAMergeBaseThatFailsEndsNotReady(t *testing.T) {
	t.Parallel()
	for _, asked := range []string{untooled, "a.go"} {
		e := explainWorld(t, map[string]string{"a.go": "package p\n", nestedPinFile: nestedPin, "x/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n")})
		e.SeedRepo(e.root, porttest.Repo{Index: e.files})
		// a rule asked fetches the release, which a path reads of the cache
		if _, err := e.explain(t, "", untooled); err != nil {
			t.Fatal(err)
		}
		e.ask.BaseRef = "origin/main"
		e.ask.OpenHistory = func() (port.History, error) { return unreadBase{e.Ports().History}, nil }
		if _, err := e.explain(t, "", asked); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "git failed") {
			t.Errorf("explain %s: err = %v, want not ready saying that git failed", asked, err)
		}
	}
}
