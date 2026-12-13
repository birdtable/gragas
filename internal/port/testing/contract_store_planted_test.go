package porttest_test

import (
	"context"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	storeQuery = "SELECT rule_id FROM rules WHERE part = ?"
	storeView  = "file_rules"
)

func storeRowsOf() model.StoreRows {
	return model.StoreRows{Columns: []string{"rule_id"}, Rows: [][]any{{"r1"}, {int64(2)}, {nil}, {1.5}, {true}}}
}

func viewRowsOf() model.StoreRows {
	return model.StoreRows{Columns: []string{"path", "rule_id"}, Rows: [][]any{{"a.go", "r1"}}}
}

// storeBuild is the Store suite's maker over the fake, with plant wrapping
// each rulebook it loads; nil is the control, the fake as it is.
func storeBuild(plant func(port.Rulebook) port.Rulebook) contracttest.StoreMaker {
	return func(t *testing.T) contracttest.StoreSetup {
		t.Helper()
		w := porttest.NewWorld(t)
		root := w.Seed("/work/a", nil)
		w.SeedStore(root, porttest.StoreSeed{Selects: map[string]model.StoreRows{storeQuery: storeRowsOf()},
			Views: map[string]model.StoreRows{storeView: viewRowsOf()}})
		s := w.Ports().Store
		if plant != nil {
			s = plantedStore{s, plant}
		}
		return contracttest.StoreSetup{S: s, Root: root, Query: storeQuery, Params: []any{"go"}, Rows: storeRowsOf(),
			View: storeView, ViewRows: viewRowsOf()}
	}
}

type plantedStore struct {
	port.Store
	plant func(port.Rulebook) port.Rulebook
}

func (p plantedStore) Load(ctx context.Context, root model.Root) (port.Rulebook, error) {
	rb, err := p.Store.Load(ctx, root)
	if err != nil {
		return nil, err
	}
	return p.plant(rb), nil
}

// passesAny: any query is the good query, so a write is answered with rows.
type passesAny struct{ port.Rulebook }

func (p passesAny) Select(ctx context.Context, _ string, params ...any) (model.StoreRows, error) {
	return p.Rulebook.Select(ctx, storeQuery, params...)
}

// anyView: a view that is none answers no rows and no error.
type anyView struct{ port.Rulebook }

func (a anyView) View(ctx context.Context, name string) (model.StoreRows, error) {
	rows, err := a.Rulebook.View(ctx, name)
	if err != nil {
		return model.StoreRows{}, nil
	}
	return rows, nil
}

// neverClosed: Close does nothing, so every call after it still answers.
type neverClosed struct{ port.Rulebook }

func (neverClosed) Close() error { return nil }

// oddCell: a driver's own type in a cell.
type oddCell struct {
	port.Rulebook
	cell any
}

func (o oddCell) Select(ctx context.Context, q string, params ...any) (model.StoreRows, error) {
	rows, err := o.Rulebook.Select(ctx, q, params...)
	if err != nil {
		return rows, err
	}
	rows.Rows = append([][]any{{o.cell}}, rows.Rows[1:]...)
	return rows, nil
}

// sharesItsAnswer: the rulebook hands out its own rows, so a change to an
// answer is a change to the next.
type sharesItsAnswer struct {
	port.Rulebook
	kept map[string]model.StoreRows
}

func (s sharesItsAnswer) View(ctx context.Context, name string) (model.StoreRows, error) {
	if r, ok := s.kept[name]; ok {
		return r, nil
	}
	r, err := s.Rulebook.View(ctx, name)
	s.kept[name] = r
	return r, err
}

// TestAStoreThatBreaksAPromiseFailsTheStoreSuite: each plant breaks one
// promise of the port, and the suite must go red on it, with the line shown.
// The control is the fake as it is.
func TestAStoreThatBreaksAPromiseFailsTheStoreSuite(t *testing.T) {
	t.Parallel()
	plants := []struct {
		label, want string
		plant       func(port.Rulebook) port.Rulebook
	}{
		{"passes a write", "error = <nil>, want ErrNotSelect", func(r port.Rulebook) port.Rulebook { return passesAny{r} }},
		{"answers a view that is none", "error = <nil>, want ErrNoView", func(r port.Rulebook) port.Rulebook { return anyView{r} }},
		{"answers after Close", "after Close error = <nil>, want ErrClosed", func(r port.Rulebook) port.Rulebook { return neverClosed{r} }},
		{"a []byte cell", "answered a cell of a type that is not the port's: row 0, cell 0 is a []uint8", func(r port.Rulebook) port.Rulebook { return oddCell{r, []byte("x")} }},
		{"a time.Time cell", "row 0, cell 0 is a time.Time", func(r port.Rulebook) port.Rulebook { return oddCell{r, time.Unix(0, 0)} }},
		{"shares its answer", "after a change", func(r port.Rulebook) port.Rulebook { return sharesItsAnswer{r, map[string]model.StoreRows{}} }},
	}
	for _, p := range plants {
		t.Run(p.label, func(t *testing.T) {
			t.Parallel()
			if passes(t, p.label, p.want, func(t *testing.T) {
				t.Helper()
				contracttest.Store(t, storeBuild(p.plant))
			}) {
				t.Errorf("a store that %s passed the Store suite", p.label)
			}
		})
	}
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		if !passes(t, control, "", func(t *testing.T) {
			t.Helper()
			contracttest.Store(t, storeBuild(nil))
		}) {
			t.Error("the control, the fake as it is, failed the Store suite")
		}
	})
}
