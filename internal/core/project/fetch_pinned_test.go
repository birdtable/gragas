package project_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// bumped is a world whose pin names release 1.1.0 past the lock's 1.0.0, and
// what both fetches take, the tag of 1.1.0 stating the copy's sum.
func bumped(t *testing.T) (*porttest.World, project.FetchFrom) {
	t.Helper()
	w := fetchWorld(t)
	w.SeedRelease(releaseFrom, "v1.1.0", releaseFiles())
	w.Seed(repoDir, git(map[string]string{pinName: strings.Replace(lockedPin, `"version":"1.0.0"`, `"version":"1.1.0"`, 1)}))
	return w, holding(from(w.Ports(), releaseSum(t)), lockedAt(releaseSum(t)))
}

func runFetch(t *testing.T, p port.Ports, from project.FetchFrom) (model.Fetch, error) {
	t.Helper()
	return project.Fetch(t.Context(), p.Tree, p.FileNames, from, repoDir, pinName)
}

// TestASecondFetchOfABumpedPinAsksTheSourceNothing: a copy that is what its
// tag states is kept, and the source may be out of reach.
//
// Risk: every fetch takes a good copy away, and a run with no network leaves
// the project without the release it had.
func TestASecondFetchOfABumpedPinAsksTheSourceNothing(t *testing.T) {
	t.Parallel()
	w, from := bumped(t)
	p := w.Ports()
	if got, err := runFetch(t, p, from); err != nil || got.Pinned == nil || got.Pinned.State != model.FetchPlaced {
		t.Fatalf("Fetch = %+v, %v, want the pin's release placed", got, err)
	}
	unreached := &countedMedium{Medium: p.Medium, fail: true}
	from.Medium = unreached
	for range 2 {
		got, err := runFetch(t, p, from)
		if err != nil || got.State != model.FetchHeld || got.Pinned == nil || got.Pinned.State != model.FetchHeld || unreached.asked != 0 {
			t.Fatalf("Fetch = %+v, %v, asked the source %d times, want both held and nothing asked", got, err, unreached.asked)
		}
	}
}

// TestFetchPlanSaysACopyItsTagDoesNotStateIsNotHeld: the dry run compares as
// the fetch does.
func TestFetchPlanSaysACopyItsTagDoesNotStateIsNotHeld(t *testing.T) {
	t.Parallel()
	w, held := bumped(t)
	p := w.Ports()
	if _, err := runFetch(t, p, held); err != nil {
		t.Fatal(err)
	}
	other := holding(from(p, "t2:0000000000000000000000000000000000000000000000000000000000000000"), held.Lock)
	for state, f := range map[model.FetchState]project.FetchFrom{model.FetchHeld: held, model.FetchChanged: other} {
		got, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, f, repoDir, pinName)
		if err != nil || got.Pinned == nil || got.Pinned.State != state {
			t.Errorf("FetchPlan = %+v, %v, want the pin's release %q", got, err, state)
		}
	}
}

// TestFetchRemovesAPinnedCopyItsTagDoesNotState: a fetch with --apply removes
// the cached copy of the pin's release that is not what its tag states, and
// ends refused when the release fetched afresh is not that either.
//
// Risk: a copy no tag states stays in the cache and is read as the release.
func TestFetchRemovesAPinnedCopyItsTagDoesNotState(t *testing.T) {
	t.Parallel()
	w, held := bumped(t)
	p := w.Ports()
	if _, err := runFetch(t, p, held); err != nil {
		t.Fatal(err)
	}
	other := holding(from(p, "t2:0000000000000000000000000000000000000000000000000000000000000000"), held.Lock)
	_, err := runFetch(t, p, other)
	if _, refused := errors.AsType[*project.TagRefused](err); !refused {
		t.Fatalf("Fetch = %v, want the release refused over its tag", err)
	}
	got, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, held, repoDir, pinName)
	if err != nil || got.State != model.FetchHeld || got.Pinned == nil || got.Pinned.State != model.FetchMissing {
		t.Errorf("FetchPlan = %+v, %v, want the lock's release held and no copy of the pin's", got, err)
	}
}

// TestAChangedPinnedCopyIsFetchedAfreshAndKept: a byte planted in the cached
// copy of the pin's release is a changed copy to a dry run; fetch removes it,
// fetches the release afresh and keeps what its tag states.
//
// Risk: the changed copy stays, or is removed and nothing replaces it.
func TestAChangedPinnedCopyIsFetchedAfreshAndKept(t *testing.T) {
	t.Parallel()
	w, held := bumped(t)
	p := w.Ports()
	if _, err := runFetch(t, p, held); err != nil {
		t.Fatal(err)
	}
	book, err := cachedRoot(t.Context(), p.Medium, releaseFrom, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
	got, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, held, repoDir, pinName)
	if err != nil || got.Pinned == nil || got.Pinned.State != model.FetchChanged {
		t.Fatalf("FetchPlan = %+v, %v, want the pin's copy changed", got, err)
	}
	if got, err = runFetch(t, p, held); err != nil || got.Pinned == nil || got.Pinned.State != model.FetchPlaced {
		t.Fatalf("Fetch = %+v, %v, want the pin's release placed again", got, err)
	}
	got, err = project.FetchPlan(t.Context(), p.Tree, p.FileNames, held, repoDir, pinName)
	if err != nil || got.Pinned == nil || got.Pinned.State != model.FetchHeld {
		t.Errorf("FetchPlan after Fetch = %+v, %v, want the pin's release held", got, err)
	}
}

// countedMedium counts the releases asked of the source, and with fail answers
// none of them, as a source out of reach does.
type countedMedium struct {
	port.Medium
	asked int
	fail  bool
}

func (m *countedMedium) Release(ctx context.Context, from, version string) (model.Placed, error) {
	m.asked++
	if m.fail {
		return model.Placed{}, errors.New("the source cannot be reached")
	}
	return m.Medium.Release(ctx, from, version)
}
