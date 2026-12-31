package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestEachLockIsHeldToTheListOfItsOwnRelease: the list check has of the release
// it read holds that release's lock alone, by its fingerprint; the lock of
// another release at the same version is held to that release's own list.
//
// Risk: a lock that lacks a row passes by the list of a release that ships no
// plugin. Planted: the list check has taken for every lock.
func TestEachLockIsHeldToTheListOfItsOwnRelease(t *testing.T) {
	t.Parallel()
	const plugin = "plugins/zed/1.0.0/plugin.json"
	first := &model.LockRecord{Rulebooks: []model.LockRulebook{{Version: "1.0.0", Fingerprint: "sha256:a"}}}
	second := &model.LockRecord{Rulebooks: []model.LockRulebook{{Version: "1.0.0", Fingerprint: "sha256:b"}}}
	own := heldList{hash: "sha256:a", state: listHad}
	reader := func(books ...heldBook) bundlesAt {
		return bundlesAt{is: pluginsAt{pinned: true, books: books}, lists: []string{plugin}}
	}
	if err := wholeLock(t.Context(), reader(heldBook{lock: first}), "/proj", own); err != nil {
		t.Errorf("the lock of the list ends on %v, want it whole", err)
	}
	err := wholeLock(t.Context(), reader(heldBook{lock: first}, heldBook{lock: second}), "/proj", own)
	if gap, ok := errors.AsType[*UnrowedLock](err); !ok || len(gap.Plugins) != 1 || gap.Plugins[0].Name != "zed" {
		t.Errorf("the lock of another release ends on %v, want it to lack zed", err)
	}
}

// TestAnOpeningOverAnUnreadListIsStillNotApproved: where the lock of a plugin
// that is not approved could not be compared, its opening says why and is still
// the refusal of a plugin that is not approved.
//
// Risk: a caller that goes on over any error but that one opens or skips the
// plugin. Planted: the reason given alone; the reason left out.
func TestAnOpeningOverAnUnreadListIsStillNotApproved(t *testing.T) {
	t.Parallel()
	why := errors.New("the copy can't be read")
	b := bundlesAt{is: pluginsAt{pinned: true, books: []heldBook{{lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Fingerprint: "sha256:a"}}}}}}, unread: why}
	_, err := LockedPlugins{Plugins: opensNone{why: port.ErrNotApproved}, Bundles: b, Trust: approvals{}}.Open(t.Context(), "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
	if !errors.Is(err, port.ErrNotApproved) || !errors.Is(err, why) {
		t.Errorf("the opening ends on %v, want it not approved, with why", err)
	}
}
