package porttest_test

import (
	"context"
	"testing"
	"time"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const storeQuery = "SELECT ? AS value"

func storeRowsOf() model.StoreRows {
	return model.StoreRows{Columns: []string{"value"}, Rows: [][]any{{"r1"}, {int64(2)}, {nil}, {1.5}, {true}}}
}

// storeInputs are the tables, checks and files a test hands the store: values
// the fake never reads, so none of them is a table of the product.
func storeInputs() ([]ddl.Table, []port.TableCheck, []model.StoreFile) {
	return []ddl.Table{{Name: "t"}}, []port.TableCheck{{Name: "c", Query: "SELECT 1 WHERE false"}},
		[]model.StoreFile{{Name: "a.jsonl", Data: []byte("{}\n")}}
}

// storeBuild is the Store suite's maker over the fake, with plant wrapping
// each rulebook it loads and loose wrapping the store; nil is the control, the
// fake as it is.
func storeBuild(plant func(port.Rulebook) port.Rulebook, loose func(port.Store) port.Store) contracttest.StoreMaker {
	return func(t *testing.T) contracttest.StoreSetup {
		t.Helper()
		w := porttest.NewWorld(t)
		w.SeedStore(porttest.StoreSeed{Selects: map[string]model.StoreRows{storeQuery: storeRowsOf()}})
		s := w.Ports().Store
		if plant != nil {
			s = plantedStore{s, plant}
		}
		if loose != nil {
			s = loose(s)
		}
		tables, checks, files := storeInputs()
		return contracttest.StoreSetup{S: s, Tables: tables, Checks: checks, Files: files, Query: storeQuery, Params: []any{"go"}, Rows: storeRowsOf()}
	}
}

type plantedStore struct {
	port.Store
	plant func(port.Rulebook) port.Rulebook
}

func (p plantedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	rb, err := p.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, err
	}
	return p.plant(rb), nil
}

// takesNone: a store that makes itself from no tables, by handing its own.
type takesNone struct{ port.Store }

func (t takesNone) Load(ctx context.Context, _ []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	tables, _, _ := storeInputs()
	return t.Store.Load(ctx, tables, checks, definitions, files)
}

// takesAnyDefinition: a store that takes the definitions as given or none: it
// loads with none, so a definition that writes is never looked at.
type takesAnyDefinition struct{ port.Store }

func (t takesAnyDefinition) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, _ []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	return t.Store.Load(ctx, tables, checks, nil, files)
}

// passesAny: any query is the good query, so a write is answered with rows.
type passesAny struct{ port.Rulebook }

func (p passesAny) Select(ctx context.Context, _ string, params ...any) (model.StoreRows, error) {
	return p.Rulebook.Select(ctx, storeQuery, params...)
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

func (s sharesItsAnswer) Select(ctx context.Context, q string, params ...any) (model.StoreRows, error) {
	if r, ok := s.kept[q]; ok {
		return r, nil
	}
	r, err := s.Rulebook.Select(ctx, q, params...)
	s.kept[q] = r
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
		loose       func(port.Store) port.Store
	}{
		{"passes a write", "error = <nil>, want ErrNotSelect", func(r port.Rulebook) port.Rulebook { return passesAny{r} }, nil},
		{"answers after Close", "after Close error = <nil>, want ErrClosed", func(r port.Rulebook) port.Rulebook { return neverClosed{r} }, nil},
		{"a []byte cell", "answered a cell of a type that is not the port's: row 0, cell 0 is a []uint8", func(r port.Rulebook) port.Rulebook { return oddCell{r, []byte("x")} }, nil},
		{"a time.Time cell", "row 0, cell 0 is a time.Time", func(r port.Rulebook) port.Rulebook { return oddCell{r, time.Unix(0, 0)} }, nil},
		{"shares its answer", "after a change", func(r port.Rulebook) port.Rulebook { return sharesItsAnswer{r, map[string]model.StoreRows{}} }, nil},
		{"loads a definition that writes", "Load(a definition that writes) error = <nil>", nil, func(s port.Store) port.Store { return takesAnyDefinition{s} }},
		{"loads with no tables", "Load(no tables) error = <nil>", nil, func(s port.Store) port.Store { return takesNone{s} }},
	}
	for _, p := range plants {
		t.Run(p.label, func(t *testing.T) {
			t.Parallel()
			if passes(t, p.label, p.want, func(t *testing.T) {
				t.Helper()
				contracttest.Store(t, storeBuild(p.plant, p.loose))
			}) {
				t.Errorf("a store that %s passed the Store suite", p.label)
			}
		})
	}
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		if !passes(t, control, "", func(t *testing.T) {
			t.Helper()
			contracttest.Store(t, storeBuild(nil, nil))
		}) {
			t.Error("the control, the fake as it is, failed the Store suite")
		}
	})
}
