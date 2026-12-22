package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func upgradePin(version string) project.Loaded {
	return project.Loaded{Pin: model.Pin{Rulebook: "acme", Version: version, Source: "https://example.test/acme"}, PinPath: ".gragas/pin.json"}
}

func upgradeLock(rulebook, version string) *model.LockRecord {
	return &model.LockRecord{Release: rulebook, Version: version}
}

// TestAnUpgradeStopsWhereThereIsNothingToMoveForward: what the project's own
// files say before anything is fetched. A pin naming a folder is nothing to
// upgrade; no lock is not ready, offering init; a lock of another rulebook or
// at no release's version, a version given that is none, and a pin put back
// behind the lock are refused. A version given goes on past a pin put back.
// Risk: a pin pointed back, or at another rulebook, planned as an upgrade.
func TestAnUpgradeStopsWhereThereIsNothingToMoveForward(t *testing.T) {
	t.Parallel()
	folder := upgradePin("")
	folder.Pin.Source = "../acme"
	for _, tc := range []struct {
		name     string
		pin      project.Loaded
		lock     *model.LockRecord
		given    string
		upToDate bool
		word     model.Word
		hint     string
		says     string
		noLock   bool
	}{
		{name: "behind the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.2.0")},
		{name: "at the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.3.0")},
		{name: "a version given over a pin put back", pin: upgradePin("1.1.0"), lock: upgradeLock("acme", "1.2.0"), given: "1.3.0"},
		{name: "a lock at a prerelease", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.2.0-rc.1"), word: model.Refused, hint: statusLine, says: "1.2.0-rc.1"},
		{name: "a folder given for a version", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.2.0"), given: "../1.3.0", word: model.Refused, hint: "name the release to upgrade to by its version, as 1.2.0", says: "not a version"},
		{name: "a folder pin", pin: folder, lock: upgradeLock("acme", "1.2.0"), upToDate: true, says: "no release to upgrade"},
		{name: "a folder pin with no lock", pin: folder, upToDate: true, says: "no release to upgrade"},
		{name: "no lock", pin: upgradePin("1.3.0"), word: model.NotReady, hint: project.InitLine, says: "no .gragas/lock.json", noLock: true},
		{name: "another rulebook", pin: upgradePin("1.3.0"), lock: upgradeLock("other", "1.2.0"), word: model.Refused, hint: statusLine, says: "a switch, not an upgrade"},
		{name: "ahead of the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.10.0"), word: model.Refused, hint: statusLine, says: "is older than 1.10.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := upgradable(tc.pin, tc.lock, ".gragas/lock.json", tc.given)
			stop, isStop := errors.AsType[*upgradeStop](err)
			if errors.Is(err, errNoLock) != tc.noLock {
				t.Errorf("got %v, which says of a missing lock %v, want %v", err, !tc.noLock, tc.noLock)
			}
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
				t.Fatalf("got %v, want the target looked for", err)
			}
		})
	}
}

// TestAnUpgradeEndsOnItsStop: a stop ends on its own word and line, and any
// other error is no refusal. Risk: a stop reported as a plain failure with
// nothing to type.
func TestAnUpgradeEndsOnItsStop(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		word model.Word
		hint string
	}{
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
