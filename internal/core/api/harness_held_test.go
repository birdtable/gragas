package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// shippedBoth is the files of a release that ships the tool's plugin zed 1.0.0
// and the harness's fixture 1.0.0, and the lock's rows of the two.
func shippedBoth() (map[string]string, []model.LockPlugin) {
	ships, zed := shippedZed()
	manifest, module := harnessManifest("fixture", "1.0.0"), listWasm()
	b := pluginbundle.BundleOf([]model.File{{Path: "plugin.json", Data: manifest}, {Path: "plugin.wasm", Data: module}})
	ships["plugins/fixture/1.0.0/plugin.json"], ships["plugins/fixture/1.0.0/plugin.wasm"] = string(manifest), string(module)
	return ships, append([]model.LockPlugin{{Name: "fixture", Version: "1.0.0", Digest: string(b.Read)}}, zedRow(zed)...)
}

// optedInto is the edit of a project's files that lists one file as written by
// the harness fixture, which is what an opt-in leaves in the lock.
func optedInto(t *testing.T) func(map[string]string) {
	t.Helper()
	return func(f map[string]string) {
		const at = ".gragas/lock.json"
		lock, err := project.ReadLockRecord(at, []byte(f[at]))
		if err != nil {
			t.Fatal(err)
		}
		lock.Written = []model.WrittenFile{{Path: ".harness/rules/INDEX.md", Digest: model.Digest(digest.Prefixed([]byte("index\n"))), Plugin: "fixture"}}
		data, err := project.WriteLockRecord(lock)
		if err != nil {
			t.Fatal(err)
		}
		f[at] = string(data)
	}
}

// lockShown is ShowLock of the project /proj over b.
func lockShown(t *testing.T, w *porttest.World, b port.Bundles) ([]model.PluginApproval, error) {
	t.Helper()
	p := w.Ports()
	return coreapi.ShowLock(t.Context(), b, p.Trust, p.Tree, "/proj")
}

// TestAReleaseAndItsLockAreApprovedForOneDigest: the plugins of a release named
// by itself and those of the lock a project holds it by are the same rows, a
// harness's among them, under one digest. The harness is off in both until the
// lock lists a file as written by it, and in neither after.
//
// Risk: the yes given before a release is pinned covers less than its lock, or
// a row in the lock is taken for an opt-in. Planted: a release's harness left
// out of its rows, and the row read as the opt-in.
func TestAReleaseAndItsLockAreApprovedForOneDigest(t *testing.T) {
	t.Parallel()
	for name, on := range map[string]bool{"not opted in": false, "opted in": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, rows := shippedBoth()
			var edit func(map[string]string)
			if on {
				edit = optedInto(t)
			}
			w, b, l, rs := pinnedWith(t, ships, rows, edit)
			ofLock, err := lockShown(t, w, b)
			if err != nil || len(ofLock) != 2 {
				t.Fatalf("ShowLock = %+v, %v; want fixture and zed", ofLock, err)
			}
			from := model.NamedRelease{Source: l.Pin.Source, Version: l.Pin.Version, ContentHash: l.Records.Lock.First().Fingerprint}
			ofRelease, err := coreapi.PluginReleaseApprovals(t.Context(), withBundles(w.Ports(), b), "/proj", from, rs)
			if err != nil || len(ofRelease) != 2 {
				t.Fatalf("PluginReleaseApprovals = %+v, %v; want fixture and zed", ofRelease, err)
			}
			if got, want := rowsOf(t, ofRelease), rowsOf(t, ofLock); got != want {
				t.Errorf("the release's digest is %s and its lock's %s, want one", got, want)
			}
			for from, shown := range map[string][]model.PluginApproval{"the lock": ofLock, "the release": ofRelease} {
				h := shown[0].Harness
				if shown[0].Name != "fixture" || h == nil || h.Off == on || h.Folder != ".harness/rules" || shown[1].Harness != nil {
					t.Errorf("%s shows %+v with the harness %+v; want off %v", from, shown, h, !on)
				}
			}
		})
	}
}

// TestARowItsReleaseDoesNotShipStopsTheYes: a row of the lock whose plugin the
// release has no folder for is named, and nothing of the lock is approved.
//
// Risk: a person says yes to a list that leaves a row out. Planted: the row
// passed over.
func TestARowItsReleaseDoesNotShipStopsTheYes(t *testing.T) {
	t.Parallel()
	ships, rows := shippedBoth()
	want := rowsOf(t, []model.PluginApproval{{Name: "fixture", Version: "1.0.0", Digest: model.Digest(rows[0].Digest)}, {Name: "zed", Version: "1.0.0", Digest: model.Digest(rows[1].Digest)}})
	maps.DeleteFunc(ships, func(at, _ string) bool { return strings.HasPrefix(at, "plugins/fixture/") })
	w, b, _, _ := pinnedWith(t, ships, rows, nil)
	p := w.Ports()
	_, showing := lockShown(t, w, b)
	_, approving := coreapi.ApproveLock(t.Context(), b, p.Trust, p.Tree, "/proj", want)
	for name, err := range map[string]error{"ShowLock": showing, "ApproveLock": approving} {
		row, ok := errors.AsType[*coreapi.UnshippedPlugin](err)
		if !ok || row.Ref != (model.PluginRef{Name: "fixture", Version: "1.0.0"}) || !coreapi.PluginRefused(err) || !strings.Contains(err.Error(), "fixture@1.0.0") {
			t.Errorf("%s = %v; want fixture 1.0.0 named as a row that is not shipped", name, err)
		}
	}
	for _, row := range rows {
		if approvedNow(t, w, row.Digest) {
			t.Errorf("%s was approved", row.Name)
		}
	}
}

// TestAHarnessBehindALinkStopsOnlyWhatWritesThere: a project whose harness
// folder is a link can say yes to its lock while the harness is off, since
// nothing is written there. The harness shown alone, and the lock of a project
// that is opted in to it, are refused.
//
// Risk: files written where a link leads, or a tool's plugin that waits for a
// folder nobody uses. Planted: the places held never, and held always.
func TestAHarnessBehindALinkStopsOnlyWhatWritesThere(t *testing.T) {
	t.Parallel()
	ships, rows := shippedBoth()
	w, b, _, _ := pinnedWith(t, ships, rows, nil)
	w.Link("/proj", ".harness", "elsewhere")
	if shown, err := lockShown(t, w, b); err != nil || len(shown) != 2 {
		t.Errorf("off: ShowLock = %+v, %v; want both plugins", shown, err)
	}
	p := w.Ports()
	if got, err := coreapi.ShowPlugin(t.Context(), b, p.Trust, p.Tree, "/proj", "fixture"); !errors.Is(err, port.ErrManifest) {
		t.Errorf("alone: ShowPlugin = %+v, %v; want ErrManifest", got, err)
	}
	w, b, _, _ = pinnedWith(t, ships, rows, optedInto(t))
	w.Link("/proj", ".harness", "elsewhere")
	if shown, err := lockShown(t, w, b); !errors.Is(err, port.ErrManifest) {
		t.Errorf("opted in: ShowLock = %+v, %v; want ErrManifest", shown, err)
	}
}
