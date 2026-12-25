package coreapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// refusingStore refuses the tables of release 1.2.0 with err.
type refusingStore struct {
	port.Store
	err error
}

func (s refusingStore) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	for _, f := range files {
		if bytes.Contains(f.Data, []byte("1.2.0")) {
			return nil, s.err
		}
	}
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// TestAnUpgradeToRefusedTablesAsksTheMaintainer: a copy that reads and whose
// tables are refused is the release's fault, which making the cache readable
// mends nothing of. Planted failure: every error of the tables said as a fault
// of the cache.
func TestAnUpgradeToRefusedTablesAsksTheMaintainer(t *testing.T) {
	t.Parallel()
	held := upRelease(t, "1.0.0")
	next := upRelease(t, "1.2.0")
	sum := porttest.TreeSum(held)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0", sum), upLock: upLockOf("1.0.0", sum, held)},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.0.0", held)
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
	for name, refused := range map[string]error{
		"a refused rulebook": fmt.Errorf("%w: a row breaks a key", port.ErrRulebookRefused),
		"bad tables":         fmt.Errorf("%w: a table has no row", format.ErrBadTables),
	} {
		w := upWorld(t, u)
		p := w.Ports()
		p.Store = refusingStore{Store: p.Store, err: refused}
		ch, r, err := coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
			coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)})
		if ch != nil || err != nil || r == nil {
			t.Fatalf("%s: got %v, %+v, %v; want a refusal", name, ch, r, err)
		}
		if r.Word() != model.NotReady || !strings.HasSuffix(r.Hint(), "to mend release 1.2.0") || !strings.Contains(r.Observed(), errors.Unwrap(refused).Error()) {
			t.Errorf("%s: ends %s %q with %q", name, r.Word(), r.Observed(), r.Hint())
		}
	}
}
