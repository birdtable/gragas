package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func switchPin(source, version string) project.Loaded {
	return project.Loaded{Pin: model.Pin{Rulebook: "acme", Version: version, Source: source}, PinPath: ".gragas/pin.json"}
}

// TestASwitchStopsWhereThereIsNoReleaseToLeaveOrNoneToReach: a pin naming
// a folder has no release to leave, a target of the rulebook pinned is an
// upgrade, and a target naming no version is none; each is refused with a
// line to type. Only a release of another rulebook is planned. Risk: an
// upgrade planned as a switch, re-keying records that keep their ids.
func TestASwitchStopsWhereThereIsNoReleaseToLeaveOrNoneToReach(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		pin      project.Loaded
		rulebook string
		version  string
		hint     string
		says     string
	}{
		{name: "another rulebook", pin: switchPin("https://example.test/acme", "1.2.0"), rulebook: "globex", version: "2.0.0"},
		{name: "a folder pin", pin: switchPin("../acme", ""), rulebook: "globex", version: "2.0.0", hint: "gragas status", says: "there is none to leave"},
		{name: "the same rulebook", pin: switchPin("https://example.test/acme", "1.2.0"), rulebook: "acme", version: "1.3.0", hint: "gragas status", says: "an upgrade, not a switch"},
		{name: "no version", pin: switchPin("https://example.test/acme", "1.2.0"), rulebook: "globex", version: "latest", hint: "by its version", says: `globex at "latest", which is not a version`},
		{name: "an address for each", pin: switchPin("https://example.test/acme", "1.2.0"), rulebook: "https://someone:made-up@host.example/r", version: "https://made-up@host.example", hint: "by its version", says: `names (not shown) at "(not shown)", which`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := switchable(tc.pin, SwitchAsk{Rulebook: tc.rulebook, Version: tc.version})
			stop, isStop := errors.AsType[*switchStop](err)
			switch {
			case tc.says == "" && err != nil:
				t.Fatalf("got %v, want the switch planned", err)
			case tc.says != "" && (!isStop || stop.word != model.Refused || !strings.Contains(stop.hint, tc.hint) || !strings.Contains(stop.msg, tc.says)):
				t.Fatalf("got %v, want refused with %q, saying %q", err, tc.hint, tc.says)
			}
		})
	}
}

// TestASwitchRefusesAReleaseNotHeldNamingTheFieldToHold: the project's
// release or the target, read from the cache and refused, whether its copy
// is not held to the content hash or its bundle changed, ends the switch
// refused, naming the field to hold to its maintainer's hash, and one no hash mends
// asks for a newer release where it holds no rulebook.json, else for a built one; a release the
// cache does not hold, or any other error, is itself, and a stop ends on its
// own word and line. Risk: a target whose copy no maintainer gave the hash
// of planned from, or its refusal reported as a release to fetch again.
func TestASwitchRefusesAReleaseNotHeldNamingTheFieldToHold(t *testing.T) {
	t.Parallel()
	target := pinned{role: "target", rulebook: "globex", version: "2.0.0", field: "the switch's content hash"}
	own := pinned{role: "release", rulebook: "acme", version: "1.2.0", field: ".gragas/pin.json: content_hash"}
	notHeld := &release.Refused{Cause: release.HashMismatch, Msg: "the copy is not the one held"}
	noTable := &release.Refused{Cause: release.FileMissing, Msg: "the release " + release.NoTable, NotBuilt: true}
	unbuilt := &release.Refused{Cause: release.TagNotAnnotated, Msg: "a lightweight tag: " + release.MadeFirst, NotBuilt: true}
	for _, tc := range []struct {
		name string
		err  error
		pin  pinned
		word model.Word
		hint string
	}{
		{name: "the target not held", err: target.unread(notHeld, ""), pin: target, word: model.Refused,
			hint: "hold the switch's content hash to the content hash the maintainer of globex gives for release 2.0.0"},
		{name: "its own release not held", err: own.unread(notHeld, ""), pin: own, word: model.Refused,
			hint: "hold .gragas/pin.json: content_hash to the content hash the maintainer of acme gives for release 1.2.0"},
		{name: "a bundle changed", err: target.unread(&release.Refused{Cause: release.FileChanged, Msg: "changed"}, ""), pin: target, word: model.Refused,
			hint: "hold the switch's content hash"},
		{name: "a target with no rulebook.json", err: target.unread(noTable, ""), pin: target, word: model.Refused,
			hint: "take a newer release of globex, or ask its maintainer for one"},
		{name: "its own release with no rulebook.json", err: own.unread(noTable, ""), pin: own, word: model.Refused,
			hint: "take a newer release of acme, or ask its maintainer for one"},
		{name: "a target not built", err: target.unread(unbuilt, ""), pin: target, word: model.Refused,
			hint: "ask the maintainer of globex for a release made with gragas release"},
		{name: "its own release not built", err: own.unread(unbuilt, ""), pin: own, word: model.Refused,
			hint: "ask the maintainer of acme for a release made with gragas release"},
		{name: "not in the cache", err: target.notFetched("not held", "", port.ErrNotFetched), pin: target},
		{name: "anything else", err: errors.New("disk"), pin: target},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, stopped, err := switchEnding(heldOr(tc.err, tc.pin))
			if tc.word == "" {
				if stopped || r != nil || !errors.Is(err, tc.err) {
					t.Fatalf("got %+v, %v, %v; want %v as it is", r, stopped, err, tc.err)
				}
				return
			}
			if !stopped || err != nil || r == nil || r.Word() != tc.word || !strings.HasPrefix(r.Hint(), tc.hint) || !strings.Contains(r.Observed(), "refused (") {
				t.Fatalf("got %+v, %v, %v; want %s with %q", r, stopped, err, tc.word, tc.hint)
			}
		})
	}
	if r, stopped, err := switchEnding(nil); r != nil || stopped || err != nil {
		t.Errorf("no error ends the switch: %+v, %v, %v", r, stopped, err)
	}
}
