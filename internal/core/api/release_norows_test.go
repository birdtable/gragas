package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARulebookWithNoCheckerRowsReleasesWithNoGitOpened: a rulebook with no
// checkers.jsonl and no checkers/ folder, as most are, is planned, and the git
// a row's tests would be read from is never opened. Planted: plannedCheckers
// opening it always.
func TestARulebookWithNoCheckerRowsReleasesWithNoGitOpened(t *testing.T) {
	t.Parallel()
	const errorsFile = "language/go/rules/errors.jsonl"
	change := unblocked(t, nil)
	change[errorsFile] = strings.Replace(filesBelow(t, fixtureBase)[errorsFile], `"checker":"wrapcheck-plugin",`, "", 1)
	change["checkers.jsonl"] = ""
	w, root := fixtureWorldOf(t, "repo", oneReviewer(t, overParent(t, change)), porttest.Repo{})
	parentReleased(t, w, bookText(t, fixtureParentBook(t)))
	p := w.Ports()
	held, err := p.Tree.List(root, "", model.Every)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range held {
		if !e.Dir && strings.HasPrefix(e.Path, "checkers/") {
			if err := p.Writer.Remove(root, e.Path); err != nil {
				t.Fatal(err)
			}
		}
	}
	keptAsTables(t, w, root)
	ask := planAsk(t, root, coreapi.Releases{Contracts: p.Schema})
	ask.OpenHistory = func() port.History {
		t.Error("git was opened for a rulebook with no checker row")
		return p.History
	}
	got, err := coreapi.PlanRelease(t.Context(), p, ask)
	if err != nil || len(got.Refused) != 0 || got.Fingerprint == "" {
		t.Fatalf("plan: refused %v, fingerprint %q, %v; want a release to write", got.Refused, got.Fingerprint, err)
	}
}
