package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func upgradePin(version string) project.Loaded {
	return project.Loaded{Pin: model.Pin{Rulebook: "acme", Version: version, Source: "https://example.test/acme"}, PinPath: ".gragas/pin.json"}
}

func upgradeLock(rulebook, version string) *model.LockRecord {
	return &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: rulebook, Version: version}}}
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
		{name: "no lock", pin: upgradePin("1.3.0"), word: model.NotReady, hint: "put .gragas/lock.json back as it was committed; " + project.InitLine + " is for a project that was never locked", says: "the project holds no release to upgrade from", noLock: true},
		{name: "another rulebook", pin: upgradePin("1.3.0"), lock: upgradeLock("other", "1.2.0"), word: model.Refused, hint: statusLine, says: "a switch, not an upgrade"},
		{name: "ahead of the pin", pin: upgradePin("1.3.0"), lock: upgradeLock("acme", "1.10.0"), word: model.Refused, hint: statusLine, says: "is older than 1.10.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := upgradable(tc.pin, tc.lock, ".gragas/lock.json", tc.given, nil)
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

// unlistedMedium is a Medium whose sources' versions cannot be listed, for err.
type unlistedMedium struct {
	port.Medium
	err error
}

func (m unlistedMedium) Versions(context.Context, string) ([]string, []string, error) {
	return nil, nil, m.err
}

// refusedListing is a listing an adapter refused, with the one line that mends it.
type refusedListing struct{ model.Refusal }

func (e refusedListing) Error() string { return e.Observed() }

// TestAnUpgradeFromAnSSHSourceThatIsNotListedSaysTheWayRound: an upgrade
// lists its source whichever way the target is chosen, so for an ssh:// source
// that could not be listed it says the listing's own error, the line that mends
// it where the adapter gave one, and what is true of a key only the agent
// holds, and names a clone as the way round that, not a version. A source of
// another kind is to be made readable, as before. Planted failures: the one
// hint for every source; the adapter's line dropped.
func TestAnUpgradeFromAnSSHSourceThatIsNotListedSaysTheWayRound(t *testing.T) {
	t.Parallel()
	const seen, mend = "programs.ssh is not set", "set programs.ssh in the settings file"
	r, err := model.NewRefusal(model.NotReady, seen, nil, mend)
	if err != nil {
		t.Fatal(err)
	}
	login := errors.New("the host asked for a login")
	late := fmt.Errorf("run r-1: %w", port.ErrListingLate)
	for name, c := range map[string]struct {
		source, given string
		err           error
		says, first   string
		ssh           bool
	}{
		"ssh":                  {source: "ssh://git@example.test/acme.git", err: login, says: login.Error(), ssh: true},
		"ssh, a version given": {source: "ssh://git@example.test/acme.git", given: "1.3.0", err: login, says: login.Error(), ssh: true},
		"ssh, no ssh set":      {source: "ssh://git@example.test/acme.git", err: refusedListing{r}, says: seen, first: mend, ssh: true},
		"https":                {source: "https://example.test/acme", err: login, says: login.Error()},
		"ssh, late":            {source: "ssh://git@example.test/acme.git", err: late, says: late.Error(), first: "run gragas upgrade again; if it ends the same way"},
		"https, late":          {source: "https://example.test/acme", err: late, says: late.Error(), first: "run gragas upgrade again; if it ends the same way"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := upgradePin("1.2.0")
			l.Pin.Source = c.source
			_, err := upgradeRead{p: port.Ports{Medium: unlistedMedium{err: c.err}}, l: l, given: c.given}.source(t.Context())
			stop, ok := errors.AsType[*upgradeStop](err)
			if !ok || stop.word != model.NotReady || !strings.Contains(stop.msg, "could not be listed: "+c.says) {
				t.Fatalf("got %v, want not ready with the listing's error", err)
			}
			if got := strings.Contains(stop.msg, "a key that only your ssh agent holds"); got != c.ssh {
				t.Errorf("says %q, want it to say what the listing does not ask: %v", stop.msg, c.ssh)
			}
			if got := strings.Contains(stop.hint, "clone") && strings.Contains(stop.hint, l.PinPath); got != c.ssh {
				t.Errorf("the way round is %q, want a clone named in the pin: %v", stop.hint, c.ssh)
			}
			if !strings.HasPrefix(stop.hint, c.first) {
				t.Errorf("the way out is %q, want what mends the listing first: %q", stop.hint, c.first)
			}
			if !strings.Contains(stop.hint, "run gragas upgrade again") {
				t.Errorf("the way round is %q, want the upgrade run again", stop.hint)
			}
		})
	}
}

// TestARefusedStopSaysNoLoginFromBeneath: the plan under the lock hands a
// refused stop on whole, so the refusal its cause holds is said as the stop is.
// Risk: the command takes an adapter's own words from under the masked stop.
func TestARefusedStopSaysNoLoginFromBeneath(t *testing.T) {
	t.Parallel()
	beneath, err := model.NewRefusal(model.Refused, "https://bob:zq@example.com/book.git is refused", nil, "mend it")
	if err != nil {
		t.Fatal(err)
	}
	cause := refusedListing{beneath}
	stop := refusedOver(cause, advise("mend it"), "the release is refused")
	got := upgradePlanError(saidStop(nil, "", nil, "gragas upgrade", stop))
	ref, ok := AsRefusal(got)
	if _, held := errors.AsType[refusedListing](got); !ok || !held {
		t.Fatalf("%v, want the stop, with the refusal beneath", got)
	}
	if strings.Contains(ref.Observed(), "bob:zq") {
		t.Errorf("says %q", ref.Observed())
	}
}

// TestAnUpgradesLineThatLosesAWordGivesHelp: a line to type that would lose a
// listed name gives way to the command's help, in each kind of stop. Advice
// keeps its words, the name hidden, and a line that loses none stays whole.
//
// Risk: a line with <name> in it given to type.
func TestAnUpgradesLineThatLosesAWordGivesHelp(t *testing.T) {
	t.Parallel()
	line, _ := PluginNext(&UnapprovedPlugin{Ref: model.PluginRef{Name: "standin", Version: "1.0.0"}})
	const advice = "ask who made standin"
	for list, want := range map[string]struct{ line, words string }{
		"standin":  {"gragas upgrade --help", "ask who made <name>"},
		"zorbquux": {line, advice},
	} {
		names, err := format.ParseNames([]byte(list + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		for prose, c := range map[bool][2]string{false: {line, want.line}, true: {advice, want.words}} {
			for kind, stop := range map[string]error{
				"stop":      &upgradeStop{word: model.Refused, msg: "no", wayOn: wayOn{c[0], prose}},
				"refused":   &apply.RefusedError{Reason: "no", Hint: c[0], Advice: prose},
				"not ready": &apply.NotReadyError{Reason: "no", Hint: c[0], Advice: prose},
			} {
				ref, ends, err := upgradeEnding(saidStop(nil, "", names, "gragas upgrade", stop))
				if err != nil || !ends {
					t.Fatalf("%s: %v, want a stop", kind, err)
				}
				if ref.Hint() != c[1] || ref.Advice() != prose {
					t.Errorf("%s, advice %v, under %s: %q, want %q", kind, prose, list, ref.Hint(), c[1])
				}
			}
		}
	}
}
