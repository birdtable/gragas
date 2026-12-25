package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const unrowedLock = ".gragas/lock.json"

// lockWith is the lock in text, changed by edit.
func lockWith(t *testing.T, text string, edit func(*model.LockRecord)) string {
	t.Helper()
	lock, err := project.ReadLockRecord(unrowedLock, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	edit(&lock)
	out, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// refusesAll is a reader of plugins none of which is approved.
type refusesAll struct{ port.Plugins }

func (refusesAll) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrNotApproved
}

// TestALockWithoutAPluginsRowIsRefused: over a lock that has no row for a plugin
// among the files of its release, or one at another version, the check, the plan
// of the approval, the approval with the digest over the rows there are, the
// opening of a plugin and the opt-in to a plugin the lock has no row for each end
// not ready, naming each plugin without a row and saying to set the project up
// anew. Nothing is shown and nothing is recorded. A lock with a row for each is
// not refused so, nor is one whose release ships no plugin or was not made with
// gragas release.
//
// Risk: one approval that leaves out a plugin of the release, or covers one the
// lock doesn't name; or a release said not to ship a plugin it ships. Planted: the
// question left out of each of the five; the rows read from the release's copy;
// the version not compared.
func TestALockWithoutAPluginsRowIsRefused(t *testing.T) {
	t.Parallel()
	const table, fixture, zed, yan = "rulebook.json", "plugins/fixture/1.0.0/plugin.json", "plugins/zed/1.0.0/plugin.json", "plugins/yan/2.0.0/plugin.json"
	for name, c := range map[string]struct {
		files []string // of the release, as the lock lists them
		less  string   // the plugin whose row is taken out
		lacks string   // "" for a lock that is not refused
	}{
		"a plugin with no row":            {files: []string{table, fixture, zed, yan}, lacks: "yan 2.0.0"},
		"two with none":                   {files: []string{table, fixture, zed, yan}, less: "fixture", lacks: "fixture 1.0.0, yan 2.0.0"},
		"a row at another version":        {files: []string{table, fixture, "plugins/zed/2.0.0/plugin.json"}, lacks: "zed 2.0.0"},
		"a row for each":                  {files: []string{table, fixture, zed}},
		"a release with no plugin":        {files: []string{table, "plugins/README.md"}},
		"a release with no rulebook.json": {files: []string{fixture, zed, yan}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, rows := shippedBoth()
			rows = slices.DeleteFunc(rows, func(r model.LockPlugin) bool { return r.Name == c.less })
			held, b, _, _ := pinnedWith(t, ships, rows, func(files map[string]string) {
				files[unrowedLock] = lockWith(t, files[unrowedLock], func(l *model.LockRecord) {
					had := l.Files[0].Digest
					l.Files = nil
					for _, at := range c.files {
						l.Files = append(l.Files, model.LockFile{Path: at, Digest: had})
					}
				})
			})
			for _, row := range rows {
				held.SeedApproval(model.Approval{Digest: model.Digest(row.Digest), Ref: row.Name + "@" + row.Version})
			}
			had := len(held.Approvals())
			sum, err := pluginbundle.RowsDigest(rows)
			if err != nil {
				t.Fatal(err)
			}
			w, l, ask := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "0.2.0")
			p, tree := w.Ports(), held.Ports().Tree
			p.Bundles, p.Trust = b, held.Ports().Trust
			ask.Plugins.Root = "/proj"
			_, checked := coreapi.CheckProjectLoaded(t.Context(), p, l, ask)
			shown, asked := coreapi.ShowLock(t.Context(), b, p.Trust, tree, "/proj")
			_, opened := coreapi.LockedPlugins{Plugins: refusesAll{}, Bundles: b, Trust: p.Trust}.Open(t.Context(), "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
			ends := map[string]error{"the check": checked, "the plan": asked, "the opening": opened}
			optIn := coreapi.AgentsIn(t.Context(), withBundles(held.Ports(), b), "/proj", []string{"yan"}, coreapi.ProjectAsk{})
			in, _ := optIn(coreapi.Lines{Command: "gragas init --agents yan", Applies: "gragas init --agents yan --apply", Who: "gragas init"}, "run-1", "v0.0.0-test").Preview(t.Context())
			if in.Word != model.NotReady || in.Refusal == nil {
				t.Fatalf("the opt-in ends %q, %v; want not ready", in.Word, in.Cause)
			}
			if c.lacks == "" {
				if said := in.Refusal.Observed(); !strings.Contains(said, " ships no harness plugin yan") {
					t.Errorf("the opt-in says %q; want that the release does not ship it", said)
				}
				if name == "a row for each" && (asked != nil || len(shown) != len(rows)) {
					t.Errorf("the plan shows %d plugins, %v; want the %d of the lock", len(shown), asked, len(rows))
				}
				for by, err := range ends {
					if gap, ok := errors.AsType[*coreapi.UnrowedLock](err); ok {
						t.Errorf("%s is refused: %v", by, gap)
					}
				}
				return
			}
			if said, next := in.Refusal.Observed(), in.Refusal.Hint(); !strings.HasSuffix(said, ": it lacks "+c.lacks) || !in.Refusal.Advice() || !strings.Contains(next, "take "+unrowedLock+" away and run gragas init") {
				t.Errorf("the opt-in says %q, then %q; want the lock lacking %s, and words that set the project up anew", said, next, c.lacks)
			}
			_, ends["the approval"] = coreapi.ApproveLock(t.Context(), b, p.Trust, tree, "/proj", sum)
			for by, err := range ends {
				if _, ok := errors.AsType[*coreapi.UnrowedLock](err); !ok || !errors.Is(err, coreapi.ErrNotReady) || !strings.HasSuffix(err.Error(), ": it lacks "+c.lacks) {
					t.Errorf("%s ends on %v; want not ready, lacking %s", by, err, c.lacks)
					continue
				}
				if next, ok := coreapi.PluginNext(err); !ok || !coreapi.PluginProse(err) || !strings.Contains(next, "take "+unrowedLock+" away and run gragas init") {
					t.Errorf("%s says to do %q; want words that set the project up anew", by, next)
				}
			}
			if len(shown) != 0 || len(held.Approvals()) != had {
				t.Errorf("shown %v, approvals %v; want none shown and none recorded", shown, held.Approvals())
			}
		})
	}
}

// TestAnUpgradeOverALockWithoutARowAsksForItsTarget: an upgrade from a release
// whose plugin has no row in the lock asks for the approval of the plugins of the
// release it goes to, by their digest. Without it nothing is written, and with it
// the lock has a row for each plugin of that release, at its digest.
//
// Risk: a lock that lacks a row carried on by an upgrade, or its plugins taken as
// approved with it. Planted: the approval not asked for; the rows of the lock
// before kept.
func TestAnUpgradeOverALockWithoutARowAsksForItsTarget(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.0.0": placedText, "1.1.0": placedText},
		spoil: mergesOwn(), files: map[string]string{ownAt: ownText}, ask: func(a *coreapi.ProjectAsk) { a.Line = spaced }}
	from := u.release(t, "1.0.0")
	u.files[upLock] = lockWith(t, upLockOf("1.0.0", porttest.TreeSum(from), from), func(l *model.LockRecord) { l.Plugins = nil })
	tree := u.release(t, "1.1.0")
	shipsPlugin(t, tree, "other", extending)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		w.SeedFolderRelease(upFrom, "v1.1.0", tree)
		joins(w, rootOf(t, w))
		servedBy(w, rootOf(t, w), "other", "1.0.0", "other")
	}
	w := upWorld(t, u)
	b := bringing{w: w, root: rootOf(t, w), tree: tree, source: upFrom, hash: porttest.TreeSum(tree), ver: "1.1.0"}
	change := func() *coreapi.Change {
		ch, refusal, err := upgradeIn(t, w, u)
		if err != nil || refusal != nil {
			t.Fatalf("Upgrade: %+v, %v", refusal, err)
		}
		return ch
	}
	before, _ := w.File(b.root, upLock)
	if lock, err := project.ReadLockRecord(upLock, []byte(before)); err != nil || len(lock.Plugins) != 0 || !strings.Contains(before, "plugins/standin/1.0.0/plugin.json") {
		t.Fatalf("the lock before is %s, %v; want one that lists a plugin's files and has no row", before, err)
	}

	out := change().Apply(t.Context(), "")
	if out.Word != model.NotReady || out.Refusal == nil || out.Refusal.Hint() != b.line(t) {
		t.Errorf("without the approval it ends %q, %+v; want not ready on %q", out.Word, out.Refusal, b.line(t))
	}
	b.untouched(t, 0)
	if now, _ := w.File(b.root, upLock); now != before {
		t.Errorf("without the approval the lock became:\n%s", now)
	}

	approvesShipped(w, tree)
	if out := change().Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("with the approval it ends %q, %+v, %v; want done", out.Word, out.Refusal, out.Cause)
	}
	after, _ := w.File(b.root, upLock)
	lock, err := project.ReadLockRecord(upLock, []byte(after))
	if err != nil {
		t.Fatal(err)
	}
	ships := shippedIn(tree)
	if len(ships) != 2 || len(lock.Plugins) != len(ships) {
		t.Fatalf("the lock has the rows %+v; want one for each of the %d plugins", lock.Plugins, len(ships))
	}
	for _, row := range lock.Plugins {
		if want := string(pluginbundle.BundleOf(ships[model.PluginRef{Name: row.Name, Version: row.Version}]).Read); row.Digest != want {
			t.Errorf("the row of %s %s is at %s; want %s", row.Name, row.Version, row.Digest, want)
		}
	}
}
