package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// checkOfList is check of a project pinned to a release, under a names list
// that holds the made-up name by its hash: state is its state file, and tip the
// withdrawn list at the pin's source, or err what the source gives in its place.
// kept is the state file after the run.
func checkOfList(t *testing.T, state, tip string, err error) (got model.ProjectCheck, kept string) {
	t.Helper()
	rules := goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck"))
	w, l := projectOf(t, rules, map[string]string{stateFile: state}, "go")
	releases := releasedPin(t, w, &l, projBook(rules))
	w.CommitTip(l.Pin.Source, release.WithdrawnPath, tip)
	a := tracked(t, w, l, nil)
	w.SeedOutside("/names", madeUpHash())
	a.Files, a.WithdrawnDays, a.Releases = coreapi.ProjectNames{State: stateFile}, 7, releases
	p := w.Ports()
	if err != nil {
		p.Medium = unreadTip{p.Medium, err}
	}
	got, cerr := coreapi.CheckProjectLoaded(t.Context(), p, l, a)
	if cerr != nil {
		t.Fatal(cerr)
	}
	kept, _ = w.File(l.Root, stateFile)
	return got, kept
}

// TestCheckHidesAListedNameOfTheWithdrawnList: check's row for a withdrawn list
// that was refused or not read says why without the listed name the reason
// holds, also where the name follows a character the reason shows escaped, or
// lies where the reason is cut.
//
// Risk: a private name is printed by check that status hides. Planted: the
// state step handed no names list.
func TestCheckHidesAListedNameOfTheWithdrawnList(t *testing.T) {
	t.Parallel()
	const next = "https://example.com/next.git"
	for name, c := range map[string]struct {
		state, tip   string
		err          error
		hidden, want string
	}{
		"the archive it keeps":     {state: stateArchived("2026-11-01", behindEscape), tip: tipList("0.9.0"), hidden: madeUpName, want: listRefused + ` no longer says the rulebook is archived with the successor "` + format.MaskedName + `"`},
		"an archive that is cut":   {state: stateArchived("2026-11-01", strings.Repeat("a", 74)+" "+madeUpName), tip: tipList("0.9.0"), hidden: madeUpName[:4], want: listRefused + " no longer says"},
		"a key of the list":        {state: stateOf("2026-11-01"), tip: archivedTip(next) + `"` + behindEscape + "\": 1\n", hidden: madeUpName, want: `"` + format.MaskedName + `" is no key of the withdrawn list here`},
		"a reason that came ready": {state: stateOf("2026-11-01"), err: fmt.Errorf("the source says %q", behindEscape), hidden: madeUpName, want: listUnread},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _ := checkOfList(t, c.state, c.tip, c.err)
			rows := withdrawnRows(got)
			if strings.Contains(strings.Join(rows, "\n"), c.hidden) {
				t.Errorf("the listed name is said: %q", rows)
			}
			if !slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, c.want) }) {
				t.Errorf("withdrawn rows %q, want one saying %q", rows, c.want)
			}
		})
	}
}

// TestCheckHidesAListedSuccessor: the warning that the withdrawn list says the
// rulebook is archived names the successor without the listed name it holds, and
// the state file keeps the successor as the list says it.
//
// Risk: a private name is printed, or the next run reads another successor than
// the list's and refuses the list. Planted: the finding given the successor as
// read; the successor masked before the file is written.
func TestCheckHidesAListedSuccessor(t *testing.T) {
	t.Parallel()
	got, kept := checkOfList(t, stateOf("2026-11-01"), archivedTip(behindEscape), nil)
	f := ofKind(got, model.GateArchived)
	if len(f) != 1 {
		t.Fatalf("archived findings %+v, want one", f)
	}
	if said := got.Names.Mask(f[0].Msg); strings.Contains(said, madeUpName) {
		t.Errorf("the listed name is said: %q", said)
	}
	held, err := project.ParseState(stateFile, []byte(kept))
	if a := held.List("book").Archived; err != nil || a == nil || a.Successor != behindEscape {
		t.Errorf("the state file keeps %q (%v), want the successor as read", kept, err)
	}
}
