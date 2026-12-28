package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestARowlessLockOfAnOlderReleaseSaysToUpgrade: a lock an earlier gragas wrote
// has no plugin row, and where the release ships its plugins on a contract this
// gragas no longer reads, the refusal says to take a newer rulebook. Over plugins
// of the contract it reads, the lock was changed, and it says so as ever.
//
// Risk: a project set up before the contract moved reads its lock as damaged and
// is told to remove it. Planted: the one message for every missing row, and the
// first plugin without a row alone looked at.
func TestARowlessLockOfAnOlderReleaseSaysToUpgrade(t *testing.T) {
	t.Parallel()
	const table, yan, zed = "rulebook.json", "plugins/yan/2.0.0/plugin.json", "plugins/zed/1.0.0/plugin.json"
	for name, c := range map[string]struct {
		ships []string
		older bool // zed, the last without a row, is on an older contract
		lacks string
	}{
		"an older contract":                {ships: []string{table, zed}, older: true},
		"an older contract, not the first": {ships: []string{table, yan, zed}, older: true},
		"no contract to tell by":           {ships: []string{table, zed}, lacks: "zed 1.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, rows := shippedOnly(c.ships)
			if c.older {
				ships[zed] = `{"contract": 1}`
			}
			held, b, _, _ := pinnedWith(t, ships, rows[:0], func(files map[string]string) {
				files[unrowedLock] = lockWith(t, files[unrowedLock], func(l *model.LockRecord) { l.Plugins = nil })
			})
			_, err := coreapi.ShowLock(t.Context(), b, held.Ports().Trust, held.Ports().Tree, "/proj")
			if _, ok := errors.AsType[*coreapi.UnrowedLock](err); !ok || !errors.Is(err, coreapi.ErrNotReady) {
				t.Fatalf("ends on %v, want the lock without a row, not ready", err)
			}
			next, _ := coreapi.PluginNext(err)
			upgrades := strings.HasSuffix(err.Error(), " of the rulebook is older than this gragas can open: take a newer one with `gragas upgrade`") &&
				next == "gragas upgrade" && !coreapi.PluginProse(err)
			lacks := strings.HasSuffix(err.Error(), ": it lacks "+c.lacks) && strings.Contains(next, "run gragas init")
			if upgrades != c.older || lacks == c.older {
				t.Errorf("said %q, then %q; upgrade wanted %v", err, next, c.older)
			}
		})
	}
}
