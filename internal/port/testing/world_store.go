package porttest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StoreSeed is what a rulebook folder holds, as the fake answers it: the rows
// each query text gets, and the rows each view has. The fake runs no SQL, so a
// query it was not seeded for is a call the test did not seed.
type StoreSeed struct {
	// Selects is the rows of each query, by its text with white space at both ends trimmed.
	Selects map[string]model.StoreRows
	// Views is the rows of each view, by name.
	Views map[string]model.StoreRows
}

// StoreAsk is one Select the fake took: the query as given and its params.
type StoreAsk struct {
	Query  string
	Params []any
}

// SeedStore says what the rulebook folder at root holds. The root is a seeded
// one, and seeding it again replaces what it held.
func (w *World) SeedStore(root model.Root, s StoreSeed) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stores == nil {
		w.stores = map[model.Root]StoreSeed{}
	}
	w.stores[root] = StoreSeed{Selects: maps.Clone(s.Selects), Views: maps.Clone(s.Views)}
}

// StoreAsked is every Select the fake took, in order.
func (w *World) StoreAsked() []StoreAsk {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.storeAsked)
}

type storePort struct{ w *World }

// Load answers the rulebook of root, a seeded root whose store the test seeded;
// any other is an unseeded call.
func (p storePort) Load(ctx context.Context, root model.Root) (port.Rulebook, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("Store.Load: %w", err)
	}
	w := p.w
	w.mu.Lock()
	defer w.mu.Unlock()
	seed, ok := w.stores[root]
	if _, seeded := w.roots[root]; !ok || !seeded {
		return nil, w.unseeded("Store.Load", "%s holds no seeded store", root)
	}
	return &rulebook{w: w, seed: seed}, nil
}

type rulebook struct {
	w      *World
	seed   StoreSeed
	closed bool
}

// isSelect is whether q is one SELECT or WITH statement, as far as a fake that
// reads no literals can tell: a semicolon anywhere but at the end is refused.
func isSelect(q string) bool {
	q = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(q), ";"))
	low := strings.ToLower(q)
	if !strings.HasPrefix(low, "select ") && !strings.HasPrefix(low, "with ") {
		return false
	}
	return !strings.Contains(q, ";")
}

func (r *rulebook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	if err := ctx.Err(); err != nil {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", err)
	}
	r.w.mu.Lock()
	defer r.w.mu.Unlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", port.ErrClosed)
	}
	if !isSelect(query) {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", port.ErrNotSelect)
	}
	r.w.storeAsked = append(r.w.storeAsked, StoreAsk{Query: query, Params: slices.Clone(params)})
	rows, ok := r.seed.Selects[strings.TrimSpace(query)]
	if !ok {
		return model.StoreRows{}, r.w.unseeded("Rulebook.Select", "the query %q", query)
	}
	return cloneRows(rows), nil
}

func (r *rulebook) View(ctx context.Context, name string) (model.StoreRows, error) {
	if err := ctx.Err(); err != nil {
		return model.StoreRows{}, fmt.Errorf("Rulebook.View: %w", err)
	}
	r.w.mu.Lock()
	defer r.w.mu.Unlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("Rulebook.View: %w", port.ErrClosed)
	}
	rows, ok := r.seed.Views[name]
	if !ok {
		return model.StoreRows{}, fmt.Errorf("Rulebook.View %q: %w", name, port.ErrNoView)
	}
	return cloneRows(rows), nil
}

func (r *rulebook) Close() error {
	r.w.mu.Lock()
	defer r.w.mu.Unlock()
	r.closed = true
	return nil
}

// cloneRows is rows with its own slices, so a caller that changes an answer
// changes no seed.
func cloneRows(in model.StoreRows) model.StoreRows {
	out := model.StoreRows{Columns: slices.Clone(in.Columns), Rows: make([][]any, len(in.Rows))}
	for i, row := range in.Rows {
		out.Rows[i] = slices.Clone(row)
	}
	return out
}
