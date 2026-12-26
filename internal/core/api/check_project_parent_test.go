package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestACheckSaysTheParentsRulesWereNotJudged: a project pins a release of a
// rulebook that extends another, whose rules its check does not judge.
// Planted failure: a check that says nothing of them, and so looks whole.
func TestACheckSaysTheParentsRulesWereNotJudged(t *testing.T) {
	t.Parallel()
	// status reads the pin's file, so its source is one a release is fetched from
	w, l, release := releasePinFrom(t, "/mirrors/fixture-parent", func(d *model.Book) { d.Exclusions = []model.Exclusion{} }, nil)
	ask := asked()
	ask.Releases = release.Releases
	// check and status ask for the parent's own release, which holds none of its tags
	w.SeedRelease(string(releasedBook(t).Identity.Extends.Source), "v0.0.1", map[string]string{})
	// check reads a project in a git repository
	w.SeedRepo(l.Root, porttest.Repo{})
	got, err := coreapi.CheckProjectLoaded(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatal(err)
	}
	want := "how many rules of " + releasedBook(t).Identity.Extends.Rulebook + " were not judged isn't known"
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.HasPrefix(n.Msg, want) && n.Cause == "" }) {
		t.Errorf("check says %+v, want %q", got.NotChecked, want)
	}
	parent := model.UnjudgedRulebook{Rulebook: releasedBook(t).Identity.Extends.Rulebook, As: model.UnjudgedParent}
	if got.Holds == nil || !slices.Equal(got.Holds.Unjudged, []model.UnjudgedRulebook{parent}) {
		t.Errorf("holds record %+v, want the row %+v", got.Holds, parent)
	}
	pin := l.Pin
	pin.Tags = []string{"part:go"}
	held, ok := w.File(l.Rulebook, format.RulebookFile)
	if !ok {
		t.Fatal("the release has no bundle")
	}
	data, err := project.RenderPin(pin)
	if err != nil {
		t.Fatal(err)
	}
	lock := lockOfRelease("0.9.0", digest.Prefixed([]byte(held)), l.Records.Lock.Fingerprint)
	w.Seed(string(l.Root), map[string]string{l.PinPath: string(data), ".gragas/lock.json": lock, ".git": "gitdir: elsewhere\n"})
	status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(l.Root), l.PinPath,
		coreapi.StatusAsk{Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: ".gragas/lock.json"}, Releases: ask.Releases, Contracts: w.Ports().Schema})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(status.NotChecked, func(row string) bool { return strings.HasPrefix(row, want) }) {
		t.Errorf("status says %q, want %q", status.NotChecked, want)
	}
}
