package coreapi

// Whether a project can be switched, and the errors of a held release.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// heldOr is err as a switch ends on it: a release refused, one whose copy
// is not held to the fingerprint wanted or whose bundle changed after it was,
// ends refused, naming the field to hold to its maintainer's hash, since
// fetching it again does not mend it; one that does not show it was
// built ends refused on wayOut's words. Any other error is itself.
func heldOr(err error, pin pinned) error {
	if !RefusedRelease(err) {
		return err
	}
	return &switchStop{word: model.Refused, msg: err.Error(), cause: err,
		wayOn: advise(wayOut(err, pin, holdHint(pin)))}
}

// heldAs is nil when the release read for pin is the rulebook pin names: a
// stop, refused, when its bundle names another. The name picks the map a
// switch reads and is the rulebook its pin will name, so it is held to the
// bundle's identity, never taken as typed; with both sides held, the stop
// for the same rulebook (switchable) holds of the identities too.
func heldAs(name string, pin pinned) error {
	if name == pin.rulebook {
		return nil
	}
	return &switchStop{word: model.Refused,
		msg:   fmt.Sprintf("the %s read for %s %s is the rulebook %s", pin.role, pin.rulebook, pin.version, name),
		wayOn: advise(holdHint(pin))}
}

// switchable is nil when the project l can be switched to the release sa
// names: a stop when its pin names a folder, which has no release to leave,
// the target is the rulebook it pins already, which is an upgrade, or the
// target names no version.
func switchable(l project.Loaded, sa SwitchAsk) error {
	switch {
	case !versionText(sa.Version):
		return &switchStop{word: model.Refused, wayOn: advise("name the release to switch to by its version, as 1.2.0"),
			msg: fmt.Sprintf("the switch names %s at %q, which is not a version", ShownWord(sa.Rulebook), ShownWord(sa.Version))}
	case l.Pin.Version == "":
		return &switchStop{word: model.Refused, wayOn: toType("gragas status"),
			msg: l.PinPath + " names the rulebook's folder " + l.Pin.Source + ", read as it stands: a switch moves from a release, and there is none to leave"}
	case sa.Rulebook == l.Pin.Rulebook:
		var made error
		if l.Pin.Version == sa.Version && l.Records.Lock.ReleaseFingerprint() == sa.ContentHash {
			made = errSwitched
		}
		return &switchStop{word: model.Refused, wayOn: toType("gragas status"), cause: made,
			msg: fmt.Sprintf("%s pins %s already: moving to another release of the same rulebook is an upgrade, not a switch", l.PinPath, l.Pin.Rulebook)}
	}
	return nil
}
