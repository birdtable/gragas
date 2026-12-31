package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// forgedAt is the folder a change commits as the installed package.
const forgedAt = "vendor/rules"

// forge commits a folder of its own at forgedAt as release 1.0.1, with the pin
// and the lock changed to it, and answers its files. No source has them. With
// bundled false the folder holds a rulebook's source files alone.
func (e *packageProject) forge(t *testing.T, bundled bool) map[string]string {
	t.Helper()
	book := releaseBook(testedIdentity("0.1.0"), "k")
	book["forged.md"] = "written by the change\n"
	files := []model.LockFile{}
	if bundled {
		book[format.RulebookFile] = boundBundle(t, "1.0.1", "k")
		files = append(files, model.LockFile{Path: format.RulebookFile, Digest: digest.Prefixed([]byte(book[format.RulebookFile]))})
	}
	sum := porttest.TreeSum(book)
	lock, err := project.WriteLockRecord(model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "example",
			Version:     "1.0.1",
			Fingerprint: sum,
			Package:     forgedAt,
			Files:       files,
			Plugins:     []model.LockPlugin{},
		}},
		Tools: []model.LockFile{},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.files[project.LockPath] = string(lock)
	e.pinTo(t, "1.0.1")
	for at, text := range book {
		e.files[path.Join(forgedAt, at)] = text
	}
	e.book, e.sum = book, sum
	return book
}

// pinTo moves the pin to version.
func (e *packageProject) pinTo(t *testing.T, version string) {
	t.Helper()
	e.files[pinFile] = pinMovedTo(t, e.files[pinFile], version)
}

// awaySource is a source nothing reaches.
type awaySource struct{ port.Medium }

func (awaySource) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, errors.New("the source is out of reach")
}

// TestAPackageNoSourceHasPassesNothing: a change that commits a folder as the
// installed package, with the pin and the lock's place, version and fingerprint
// all changed to it, leaves check and status not ready where the release's tag
// does not state that fingerprint, and no command that
// writes makes a change. Only a copy fetched from the pin's source at the pin's
// hash would let them through: not a state file, not a copy fetched from another
// source or of another version, and fetch refuses other files at the source. It
// is so on an empty cache and where an earlier explain left a filled copy.
// explain and query answer.
//
// Risk: a pull request brings its own rules and check passes on them. Planted:
// readersOf answering the looking medium lets the release with no bundle
// through, and with heldAtLock giving every command the release's own entry each
// row passes status and check; project.Fetch over the looking medium holds the
// release in each row.
func TestAPackageNoSourceHasPassesNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		prepare func(t *testing.T, e *packageProject)
		away    bool
		answers bool // explain and query read the package
	}{
		{name: "the pin and the lock", answers: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.forge(t, true)
		}},
		{name: "a release with no bundle", prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.forge(t, false)
		}},
		{name: "a committed state file", answers: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.forge(t, true)
			e.files[stateFile] = stateOfBook("2026-11-22")
			e.ask.Files.State, e.ask.WithdrawnDays = stateFile, 7
		}},
		{name: "an older version fetched", answers: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.fetchCopy(t)
			e.forge(t, true)
		}},
		{name: "other files at the source", answers: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.SeedRelease(bookFrom, "v1.0.1", e.book)
			e.forge(t, true)
		}},
		{name: "the source out of reach", answers: true, away: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.forge(t, true)
		}},
		{name: "the release fetched from another source", answers: true, away: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.fetchCopy(t)
			const elsewhere = "https://example.com/elsewhere.git"
			e.SeedRelease(elsewhere, "v1.0.0", e.book)
			e.files[pinFile] = strings.ReplaceAll(e.files[pinFile], bookFrom, elsewhere)
		}},
	} {
		for _, before := range []bool{false, true} {
			name := c.name + "/an empty cache"
			if before {
				name = c.name + "/a copy filled before"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				c.prepare(t, e)
				e.install(nil)
				if before {
					e.fillCopy(t)
				}
				e.closed(t)
				p := e.Ports()
				if c.away {
					p.Medium = awaySource{p.Medium}
				}
				if got, err := coreapi.FetchAt(t.Context(), p, string(e.root), pinFile, coreapi.FetchAsk{}); err == nil {
					t.Errorf("fetch = %+v, want it refused", got)
				}
				e.closed(t)
				if !c.answers {
					return
				}
				for _, command := range []string{"explain", "query"} {
					if got := e.run(t, command); got.err != nil || !got.bookRead(e.filled(t)) || !strings.Contains(strings.Join(got.said, "\n"), "not asked") {
						t.Errorf("%s = %v, saying %q; want an answer from the package, and that the source was not asked", command, got.err, got.said)
					}
				}
				// what explain left behind opens nothing
				e.closed(t)
			})
		}
	}
}

// closed holds status, check and the commands that write to ending not ready,
// or with no plan, with no change made and no copy filled.
func (e *packageProject) closed(t *testing.T) {
	t.Helper()
	had := e.filled(t)
	for _, command := range []string{"status", "check"} {
		if got := e.run(t, command); !errors.Is(got.err, coreapi.ErrNotReady) {
			t.Errorf("%s = %v, want not ready", command, got.err)
		}
	}
	p, start := e.Ports(), string(e.root)
	ask := model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-1"}
	if ch, r, err := coreapi.PresetProject(t.Context(), p, ask, start, pinFile, e.ask); ch != nil || r == nil && !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("preset = %v, %v, %v; want not ready and no change", ch, r, err)
	}
	places := coreapi.PlacesAsk{Start: start, PinFile: pinFile, Project: e.ask, Named: map[string]any{"a": "b"}}
	if ch, r, err := coreapi.PlacesProject(t.Context(), p, ask, places); ch != nil || r == nil && !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("init --places = %v, %v, %v; want not ready and no change", ch, r, err)
	}
	if _, err := coreapi.CoverageProject(t.Context(), p, start, pinFile, e.ask); !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("coverage = %v, want not ready", err)
	}
	// an opt-in of no harness opens no plugin, and its plan reads the release;
	// a plan that cannot be made ends failed
	agents := coreapi.AgentsIn(t.Context(), p, e.root, nil, e.ask)(coreapi.Lines{Command: "gragas init --agents", Applies: "gragas init --agents --apply", Who: "gragas init"}, "run-1", "v1.0.0")
	if got, _ := agents.Preview(t.Context()); got.Word != model.Failed || !errors.Is(got.Cause, port.ErrNotFetched) {
		t.Errorf("the agent files end %q, %v; want no plan over a release that is not fetched", got.Word, got.Cause)
	}
	if now := e.filled(t); now != had {
		t.Errorf("the filled copy is %q, want it left as it was, %q", now, had)
	}
}

// TestAPinPastTheLockIsNotReadFromAFilledCopy: with the lock's release fetched
// and the pin moved to a release of which the cache has a filled copy alone,
// status warns that its checks were not held and check ends on a finding that
// says so, whether the lock names a place or none.
//
// Risk: check judges the pin's release by files no source gave. Planted:
// readersOf answering the looking medium lets check through in both rows.
func TestAPinPastTheLockIsNotReadFromAFilledCopy(t *testing.T) {
	t.Parallel()
	for name, place := range map[string]string{"the lock names a place": packageIn, "the lock names none": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.fetchCopy(t)
			if place == "" {
				lock, err := project.WriteLockRecord(model.LockRecord{
					Rulebooks: []model.LockRulebook{{
						Release:     "example",
						Version:     "1.0.0",
						Fingerprint: e.sum,
						Files:       []model.LockFile{{Path: format.RulebookFile, Digest: digest.Prefixed([]byte(e.book[format.RulebookFile]))}},
						Plugins:     []model.LockPlugin{},
					}},
					Tools: []model.LockFile{},
				})
				if err != nil {
					t.Fatal(err)
				}
				e.files[project.LockPath] = string(lock)
			}
			next := maps.Clone(e.book)
			next[format.RulebookFile] = boundBundle(t, "1.0.1", "k")
			e.pinTo(t, "1.0.1")
			e.book, e.sum = next, porttest.TreeSum(next)
			e.install(nil)
			e.fillCopy(t)
			const unread = "the checks of release 1.0.1 of example, which the pin names, were not held"
			checked := e.run(t, "check")
			if found := ofKind(checked.check, model.GateCheckPublisher); checked.err != nil || len(found) != 1 || !endsRun(checked.check) || !strings.Contains(found[0].Msg, unread) {
				t.Errorf("check = %v, %+v; want a finding that ends it, %q", checked.err, found, unread)
			}
			status := e.run(t, "status")
			of := map[model.StatusWarningKind][]string{}
			for _, w := range status.status.Warnings {
				of[w.Kind] = append(of[w.Kind], w.Msg)
			}
			if w := of[model.WarnPublisher]; status.err != nil || len(w) != 1 || !strings.Contains(w[0], unread) {
				t.Errorf("status = %v, %q; want the warning %q", status.err, w, unread)
			}
			// the package at the place is the pin's release, and not the lock's
			if w := of[model.WarnPackage]; (len(w) == 1) != (place != "") || len(of) != 1+len(w) {
				t.Errorf("status warns %q, want one of the package only where the lock names its place, and no other", of)
			}
		})
	}
}
