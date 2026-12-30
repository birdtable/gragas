package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// allSaid is every word a run says of err: its text, its reason, and what it
// saw and tells to type when it is a refusal.
func allSaid(err error) string {
	if err == nil {
		return ""
	}
	said := err.Error() + "\n" + coreapi.Reason(err)
	if ref, ok := coreapi.AsRefusal(err); ok {
		said += "\n" + ref.Observed() + "\n" + strings.Join(ref.Steps(), "\n")
	}
	return said
}

// TestARefusedParentFetchHidesAListedName: a rulebook's fetch, planned or
// applied, says no name of the list in a refusal, and with a list that cannot
// be read it ends not ready before it fetches anything. Risk: the parent
// pin's word, or the withdrawn list's, reaches the screen.
func TestARefusedParentFetchHidesAListedName(t *testing.T) {
	t.Parallel()
	const another, broken = "another hash", "a list that cannot be read"
	for where, seeded := range map[string]struct{ bundle, names string }{
		another:                 {standIn(t) + "\n", "fixture-parent\n"},
		"a machine with no git": {standIn(t), "fixture-parent\n"},
		"a withdrawn list":      {standIn(t), madeUpName + "\n"},
		broken:                  {standIn(t), "re:(\n"},
	} {
		tag, _ := parentRelease(seeded.bundle)
		w, root := completedWith(t, tag)
		w.SeedOutside("/names", seeded.names)
		w.CommitTip(parentSource, "withdrawn.json", jsonLine("format: 1\n"+madeUpName+": 1\n"))
		if where == "a machine with no git" {
			w.RemoteMissing()
		}
		ask := coreapi.FetchAsk{NamesFile: "/names", State: stateFile}
		got, err := coreapi.FetchParent(t.Context(), w.Ports(), root, parentReleases(w), ask)
		name := strings.TrimSpace(seeded.names)
		if err == nil || (where != broken && strings.Contains(allSaid(err), name)) {
			t.Errorf("%s: %+v, %q", where, got.Withdrawn, allSaid(err))
		}
		if where != broken {
			continue
		}
		_, planned := coreapi.FetchParentPlan(t.Context(), w.Ports(), root, parentReleases(w), ask)
		for _, e := range []error{err, planned} {
			if !errors.Is(e, coreapi.ErrNotReady) || cachedParent(t, w) {
				t.Errorf("%s: %v, want not ready and nothing fetched", where, e)
			}
		}
	}
}

// TestARefusedWithdrawnListHidesAListedName: the project's fetch and init
// refuse a withdrawn list without saying a listed name of it. Risk: the
// list's own word reaches the screen.
func TestARefusedWithdrawnListHidesAListedName(t *testing.T) {
	t.Parallel()
	list := "format: 1\n" + madeUpName + ": 1\n"
	w := pinnedWorld(t, list)
	w.SeedOutside("/names", madeUpName+"\n")
	ask := coreapi.FetchAsk{State: stateFile, NamesFile: "/names"}
	_, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, ask)
	if ref, ok := coreapi.AsRefusal(err); !ok || strings.Contains(allSaid(err), madeUpName) {
		t.Errorf("fetch: %+v, %q", ref, allSaid(err))
	}
	iw, root, f := projectInitWorld(t, followed(t))
	iw.CommitTip(bookFrom, "withdrawn.json", jsonLine(list))
	iw.SeedOutside("/names", madeUpName+"\n")
	f.NamesFile = "/names"
	out := newProjectInit(t, iw, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || strings.Contains(out.Refusal.Observed(), madeUpName) {
		t.Errorf("init: %s, %+v", out.Word, out.Refusal)
	}
}

// TestAWithdrawnListNotReadHidesAListedName: the note that the list was not
// checked says the pin's source, masked. Risk: a source out of reach puts its
// name on the screen.
func TestAWithdrawnListNotReadHidesAListedName(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100)
	w.Unreachable(bookFrom)
	w.SeedOutside("/names", "example\n")
	got, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, coreapi.FetchAsk{State: stateFile, NamesFile: "/names"})
	if err != nil || got.Withdrawn == nil || got.Withdrawn.NotChecked == "" || strings.Contains(got.Withdrawn.NotChecked, "example") {
		t.Errorf("fetch = %+v, %v", got.Withdrawn, err)
	}
}

// TestAParentRefusalHidesALoginInItsReason: a parent's refusal is read for
// its reason from under any wrapper, so its own words hide the login. Risk: a
// parent's source with a login reaches the screen by that way.
func TestAParentRefusalHidesALoginInItsReason(t *testing.T) {
	t.Parallel()
	w, _ := completed(t)
	cause := errors.New("git@host: denied")
	err := coreapi.FetchSaid(w.Ports().Owned, "", &coreapi.ParentError{Msg: "parent not fetched: git@host: denied", Err: cause})
	if got := allSaid(err); strings.Contains(got, "git@host") || !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("said %q", got)
	}
}
