package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheWayOutOfALockWithoutARowWorks: over a lock with no plugin row, the
// upgrade that the words name first writes a row for each plugin of the newer
// release, whether or not gragas reads the contract of the held one's plugins.
// Once the lock is taken away the upgrade has nothing to start from, so the
// words name that second.
//
// Risk: a person takes the lock away as told, init refuses the release for its
// plugin's contract, and no command is left. Planted: the two steps in the other
// order.
func TestTheWayOutOfALockWithoutARowWorks(t *testing.T) {
	t.Parallel()
	next, ok := coreapi.PluginNext(&coreapi.UnrowedLock{Plugins: []model.PluginRef{{Name: "other-lint", Version: "1.0.0"}}})
	if first := strings.Index(next, "run gragas upgrade"); !ok || first < 0 || strings.Index(next, project.LockAnew) < first {
		t.Errorf("says to do %q; want gragas upgrade, then the lock taken away", next)
	}
	for name, c := range map[string]struct {
		contract string
		gone     bool
	}{
		"a contract gragas reads":         {contract: "4"},
		"another contract":                {contract: "3"},
		"another contract, the lock gone": {contract: "3", gone: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const man = "plugins/other-lint/1.0.0/plugin.json"
			held, newer := installingRelease(t, "1.0.0", "a@1.0.0", "b@2.0.0"), installingRelease(t, "1.2.0", "a@1.1.0", "b@2.0.0")
			if !strings.Contains(held[man], `"contract": 4`) {
				t.Fatalf("%s names no contract 4:\n%s", man, held[man])
			}
			held[man] = strings.Replace(held[man], `"contract": 4`, `"contract": `+c.contract, 1)
			lock := lockWith(t, upLockOf("1.0.0", porttest.TreeSum(held), held), func(l *model.LockRecord) { l.Head().Plugins = nil })
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0"), upLock: lock},
				ask: func(a *coreapi.ProjectAsk) { a.Line = spaced },
				plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
					w.SeedFolderRelease(upFrom, "v1.0.0", held)
					w.SeedFolderRelease(upFrom, "v1.2.0", newer)
				}}
			if c.gone {
				delete(u.files, upLock)
			}
			w := upWorld(t, u)
			ch, refusal, err := upgradeIn(t, w, u)
			if c.gone {
				if ch != nil || err != nil || refusal == nil || refusal.Word() != model.NotReady {
					t.Fatalf("with no lock: %v, %+v, %v; want not ready", ch, refusal, err)
				}
				return
			}
			if refusal != nil || err != nil {
				t.Fatalf("the upgrade is refused: %+v, %v", refusal, err)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the upgrade ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			now, _ := w.File(upRepo, upLock)
			got, err := project.ReadLockRecord(upLock, []byte(now))
			if err != nil || len(got.First().Plugins) != 2 {
				t.Errorf("the lock has the rows %v, %v; want one for each of the two plugins", got.First().Plugins, err)
			}
		})
	}
}
