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
// of the approval, the approval with the digest over the rows there are and the
// opening of a plugin each end not ready, naming each plugin without a row and
// saying to set the project up anew. Nothing is shown and nothing is recorded. A
// lock with a row for each is not refused so, nor is one whose release ships no
// plugin or was not made with gragas release.
//
// Risk: one approval that leaves out a plugin of the release, or covers one the
// lock doesn't name. Planted: the question left out of each of the four; the rows
// read from the release's copy; the version not compared.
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
			if c.lacks == "" {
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
