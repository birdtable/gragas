package coreapi_test

import (
	"encoding/json"
	"github.com/birdtable/gragas/internal/core/format"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFetchAnswersWithNoListedName: what fetch and its plan answer says no
// name of the list, in a project and in a rulebook, while the state file is
// written by the pin's own words. Risk: the pin's source or a withdrawal's
// reason reaches the screen and --json.
func TestAFetchAnswersWithNoListedName(t *testing.T) {
	t.Parallel()
	listed := []string{"example", "refuses", "fixture-parent", "next-rules"}
	w := pinnedWorld(t, listOf100+"archived:\n  successor: next-rules\n  date: 2026-11-21\n")
	w.SeedOutside("/names", strings.Join(listed, "\n")+"\n")
	ask := coreapi.FetchAsk{State: stateFile, NamesFile: "/names"}
	planned, err := coreapi.FetchPlanAt(t.Context(), w.Ports(), fetchRepo, pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, ask)
	if err != nil || got.Withdrawn == nil || got.Withdrawn.Release == nil || got.Withdrawn.Archived == nil {
		t.Fatalf("fetch = %+v, %v; want the withdrawal and the archive", got, err)
	}
	tag, _ := parentRelease(standIn(t))
	pw, root := completedWith(t, tag)
	pw.SeedOutside("/names", strings.Join(listed, "\n")+"\n")
	pw.CommitTip(parentSource, "withdrawn.json", jsonLine("format: 1\nwithdrawn: []\n"))
	parentPlan, err := coreapi.FetchParentPlan(t.Context(), pw.Ports(), root, parentReleases(pw), ask)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := coreapi.FetchParent(t.Context(), pw.Ports(), root, parentReleases(pw), ask)
	if err != nil {
		t.Fatal(err)
	}
	held, err := cachedRoot(t.Context(), pw.Ports().Medium, parentSource, parentTag)
	if err != nil {
		t.Fatal(err)
	}
	pw.Seed(string(held), map[string]string{format.RulebookFile: "{}\n"})
	changed, err := coreapi.FetchParentPlan(t.Context(), pw.Ports(), root, parentReleases(pw), ask)
	if err != nil || changed.State != model.FetchChanged || changed.Why == "" {
		t.Fatalf("plan of a changed copy = %+v, %v", changed, err)
	}
	if strings.Contains(changed.Why, "fixture-parent") {
		t.Errorf("why = %q", changed.Why)
	}
	for i, one := range []model.Fetch{planned, got, parentPlan, parent, changed} {
		out, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range listed {
			if strings.Contains(string(out), name) {
				t.Errorf("answer %d says %q: %s", i, name, out)
			}
		}
	}
}

// TestAFetchAnswerHidesALoginAndKeepsASource: a member that may hold a login
// is hidden, and an address with no login is said as it is. Risk: a
// login in a pin or a reason is said, or every source is hidden.
func TestAFetchAnswerHidesALoginAndKeepsASource(t *testing.T) {
	t.Parallel()
	const hidden = "(not shown: it may hold a login)"
	w := pinnedWorld(t, listOf100)
	for source, want := range map[string]string{
		"https://host.example:8443/o/book":     "https://host.example:8443/o/book",
		"ssh://git@host.example/o/book":        "ssh://git@host.example/o/book",
		"https://bob:zq1x@host.example/o/book": hidden,
	} {
		reason := &model.FetchWithdrawal{Reason: "log in with --password zq1x"}
		archive := &model.StateArchive{Successor: "https://bob:zq1x@host.example/o/next"}
		in := model.Fetch{Source: source, Why: reason.Reason, Withdrawn: &model.FetchWithdrawn{Release: reason, Archived: archive}}
		got, err := coreapi.FetchShown(w.Ports().Owned, "", in)
		if err != nil || got.Source != want || got.Why != hidden || got.Withdrawn.Release.Reason != hidden || reason.Reason == hidden ||
			got.Withdrawn.Archived.Successor != hidden || archive.Successor == hidden {
			t.Errorf("%s: %q %q %+v %+v, %v", source, got.Source, got.Why, got.Withdrawn.Release, got.Withdrawn.Archived, err)
		}
	}
}
