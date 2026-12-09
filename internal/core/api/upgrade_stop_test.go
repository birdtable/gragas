package coreapi

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func upgradePin(version string) project.Loaded {
	return project.Loaded{Pin: model.Pin{Rulebook: "acme", Version: version, Source: "https://example.test/acme"}, PinPath: ".gragas/pin.yaml"}
}

func upgradeLock(rulebook, version string) *model.ProjectLock {
	return &model.ProjectLock{Release: model.LockRelease{Rulebook: rulebook, Version: version}}
}

// TestAnUpgradeStopsWhereThereIsNothingToMoveForward: a lock at the pin's
// release, or a pin naming a folder, is nothing to upgrade; no lock is not
// ready, offering init; a lock of another rulebook, or of a newer release,
// is refused, naming status. Only a lock behind the pin moves. Risk: a pin
// pointed back, or at another rulebook, planned as an upgrade.
func TestAnUpgradeStopsWhereThereIsNothingToMoveForward(t *testing.T) {
	t.Parallel()
	folder := upgradePin("")
	folder.Pin.Source = "../acme"
	for _, tc := range []struct {
		name     string
		pin      project.Loaded
		lock     *model.ProjectLock
		upToDate bool
		word     model.Word
		hint     string
		says     string
	}{
		{name: "behind the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.2.0")},
		{name: "at the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.3.0"), upToDate: true, says: "nothing to upgrade"},
		{name: "a folder pin", pin: folder, lock: upgradeLock("acme", "1.2.0"), upToDate: true, says: "no release to upgrade"},
		{name: "no lock", pin: upgradePin("1.3.0"), word: model.NotReady, hint: project.InitLine, says: "no .gragas/lock.yaml"},
		{name: "another rulebook", pin: upgradePin("1.3.0"), lock: upgradeLock("other", "1.2.0"), word: model.Refused, hint: statusLine, says: "a switch, not an upgrade"},
		{name: "ahead of the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.10.0"), word: model.Refused, hint: statusLine, says: "older than 1.10.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := movable(tc.pin, tc.lock, ".gragas/lock.yaml")
			stop, isStop := errors.AsType[*upgradeStop](err)
			switch {
			case tc.upToDate:
				if !errors.Is(err, ErrNothingToUpgrade) || !strings.Contains(err.Error(), tc.says) {
					t.Fatalf("got %v, want nothing to upgrade, saying %q", err, tc.says)
				}
			case tc.word != "":
				if !isStop || stop.word != tc.word || stop.hint != tc.hint || !strings.Contains(stop.msg, tc.says) {
					t.Fatalf("got %v, want %s with %q, saying %q", err, tc.word, tc.hint, tc.says)
				}
			case err != nil:
				t.Fatalf("got %v, want the move planned", err)
			}
		})
	}
}

// TestAnUpgradeRefusesACopyNotHeldAndOffersTheFetch: a cached copy not held
// to the pin or the lock, from the project's load or the release read, ends
// refused with gragas fetch --apply as the line to type; a stop ends on its
// own word and line; any other error is no refusal. Risk: a tampered copy
// planned from, or reported as a plain failure with nothing to type.
func TestAnUpgradeRefusesACopyNotHeldAndOffersTheFetch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		word model.Word
		hint string
	}{
		{name: "a copy the load refused", err: &project.CopyRefused{Path: ".gragas/pin.yaml", Msg: "content_hash differs"}, word: model.Refused, hint: project.FetchLine},
		{name: "a release refused", err: &release.Refused{}, word: model.Refused, hint: project.FetchLine},
		{name: "a stop", err: &upgradeStop{word: model.NotReady, msg: "no lock", hint: project.InitLine}, word: model.NotReady, hint: project.InitLine},
		{name: "anything else", err: errors.New("disk")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, stopped, err := upgradeEnding(tc.err)
			if tc.word == "" {
				if stopped || r != nil || err == nil {
					t.Fatalf("got %v, %v, %v; want the error passed on", r, stopped, err)
				}
				return
			}
			if err != nil || !stopped || r == nil || r.Word() != tc.word || r.Hint() != tc.hint {
				t.Fatalf("got %+v, %v, %v; want %s with %q", r, stopped, err, tc.word, tc.hint)
			}
		})
	}
}

// TestTheWithdrawnLineReadsTheCachedListAtAnyAge: the plan reads this
// machine's withdrawn list from the state file and fetches nothing. A
// target the list names is marked withdrawn whatever the list's age; one it
// does not name is not withdrawn while the list is recent, and not checked
// once it is older than withdrawn-age. A state file git tracks, or none,
// says nothing of the target, and another rulebook's list never speaks for
// it. Risk: a withdrawn target planned as any other, an old list read as
// current, or one rulebook's list read for another's release.
func TestTheWithdrawnLineReadsTheCachedListAtAnyAge(t *testing.T) {
	t.Parallel()
	const file = ".gragas/state.yaml"
	listed := "format: 2\nwithdrawn:\n  - {source: book, read: \"2026-11-01\", releases: [1.3.0]}\n  - {source: other, read: \"2026-11-30\", releases: [1.4.0]}\n"
	for _, tc := range []struct {
		name, state, to string
		tracked, none   bool
		says            string
	}{
		{name: "listed, the list old", state: listed, to: "1.3.0", says: "release 1.3.0 is withdrawn, as the list read on 2026-11-01 says"},
		{name: "not listed, the list recent", state: strings.Replace(listed, "2026-11-01", "2026-11-20", 1), to: "1.4.0", says: "release 1.4.0 is not withdrawn, as the list read on 2026-11-20 says"},
		{name: "not listed, the list old", state: listed, to: "1.4.0", says: project.NotCheckedWithdrawn + ": "},
		{name: "listed, the file tracked", state: listed, to: "1.3.0", tracked: true, says: project.NotCheckedWithdrawn + ": "},
		{name: "no state file", to: "1.3.0", none: true, says: project.NotCheckedWithdrawn + ": " + file + " is not there"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Instant(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
			files := map[string]string{}
			if !tc.none {
				files[file] = tc.state
			}
			root := w.Seed("proj", files)
			index := map[string]string{}
			if tc.tracked {
				index[file] = tc.state
			}
			w.SeedRepo(root, porttest.Repo{Index: index})
			p := w.Ports()
			ask := ProjectAsk{Files: ProjectNames{State: file}, WithdrawnDays: 7, OpenHistory: func() (port.History, error) { return p.History, nil }}
			got := withdrawnWord(t.Context(), p, project.Loaded{Root: root, Pin: model.Pin{Source: "book"}}, ask, tc.to)
			if !strings.HasPrefix(got, tc.says) {
				t.Fatalf("got %q, want it to begin %q", got, tc.says)
			}
			if tc.says == project.NotCheckedWithdrawn+": " && strings.Contains(got, "is withdrawn") {
				t.Fatalf("got %q: a list that does not speak marked the target", got)
			}
		})
	}
}
