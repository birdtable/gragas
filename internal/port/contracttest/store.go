package contracttest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StoreSetup is the Store under test and a rulebook root it holds, with the
// rows it answers: the one query Query with its Params, and the view View.
// Every adapter is seeded with the same rows, so the same suite runs on each.
type StoreSetup struct {
	S    port.Store
	Root model.Root
	// Query is a SELECT with one placeholder, Params binds it, and Rows is its answer.
	Query  string
	Params []any
	Rows   model.StoreRows
	// View is a view of the rulebook, and ViewRows its rows.
	View     string
	ViewRows model.StoreRows
}

// StoreMaker makes the setup for one subtest.
type StoreMaker func(t *testing.T) StoreSetup

// Store runs the Store suite against the port build answers.
func Store(t *testing.T, build StoreMaker) {
	t.Helper()
	storeSelect(t, build)
	storeRefusals(t, build)
	storeView(t, build)
	storeOwnership(t, build)
	storeCells(t, build)
	storeClosed(t, build)
	storeCancelled(t, build)
}

func storeSelect(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("Select answers the rows of a bound query", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		got, err := rb.Select(t.Context(), s.Query, s.Params...)
		if err != nil || !reflect.DeepEqual(got, s.Rows) {
			t.Errorf("Select(%q, %v) = %v, %v; want %v", s.Query, s.Params, got, err, s.Rows)
		}
	})
}

func storeRefusals(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("Select refuses anything but one SELECT", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		for _, q := range []string{
			"DELETE FROM rules",
			"DROP TABLE rules",
			"INSERT INTO rules VALUES (1)",
			"ATTACH 'x.db' AS x",
			"SELECT 1; DROP TABLE rules",
			"WITH d AS (DELETE FROM rules RETURNING rule_id) SELECT * FROM d",
			"WITH i AS (INSERT INTO rules VALUES (1) RETURNING 1) SELECT * FROM i",
		} {
			if _, err := rb.Select(t.Context(), q); !errors.Is(err, port.ErrNotSelect) {
				t.Errorf("Select(%q) error = %v, want ErrNotSelect", q, err)
			}
		}
	})
}

func storeView(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("View answers a view and refuses a name that is none", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		got, err := rb.View(t.Context(), s.View)
		if err != nil || !reflect.DeepEqual(got, s.ViewRows) {
			t.Errorf("View(%q) = %v, %v; want %v", s.View, got, err, s.ViewRows)
		}
		if _, err := rb.View(t.Context(), "no_such_view"); !errors.Is(err, port.ErrNoView) {
			t.Errorf("View(no_such_view) error = %v, want ErrNoView", err)
		}
	})
}

func storeOwnership(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("an answer is the caller's to change", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		first, err := rb.View(t.Context(), s.View)
		if err != nil || len(first.Rows) == 0 || len(first.Rows[0]) == 0 {
			t.Fatalf("View(%q) = %v, %v: nothing to change", s.View, first, err)
		}
		first.Rows[0][0] = "changed"
		again, err := rb.View(t.Context(), s.View)
		if err != nil || !reflect.DeepEqual(again, s.ViewRows) {
			t.Errorf("View(%q) after a change = %v, %v; want %v", s.View, again, err, s.ViewRows)
		}
	})
}

func storeClosed(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("a closed rulebook answers ErrClosed, and Close twice is fine", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		if err := rb.Close(); err != nil {
			t.Fatalf("Close() = %v", err)
		}
		if err := rb.Close(); err != nil {
			t.Errorf("second Close() = %v", err)
		}
		if _, err := rb.Select(t.Context(), s.Query, s.Params...); !errors.Is(err, port.ErrClosed) {
			t.Errorf("Select after Close error = %v, want ErrClosed", err)
		}
		if _, err := rb.View(t.Context(), s.View); !errors.Is(err, port.ErrClosed) {
			t.Errorf("View after Close error = %v, want ErrClosed", err)
		}
	})
}

func storeCancelled(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("a cancelled context is refused", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := s.S.Load(ctx, s.Root); !errors.Is(err, context.Canceled) {
			t.Errorf("Load(cancelled) error = %v, want context.Canceled", err)
		}
	})
}

func mustLoad(t *testing.T, s StoreSetup) port.Rulebook {
	t.Helper()
	rb, err := s.S.Load(t.Context(), s.Root)
	if err != nil {
		t.Fatalf("Load(%s) = %v", s.Root, err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	return rb
}

// storeCells: every cell an answer holds is one of the five types, and a row
// has a cell for each column.
func storeCells(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("every cell of an answer is one of the five types", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		got, err := rb.Select(t.Context(), s.Query, s.Params...)
		if err != nil {
			t.Fatalf("Select(%q) = %v", s.Query, err)
		}
		if err := got.Check(); err != nil {
			t.Errorf("Select(%q) answered a cell of a type that is not the port's: %v", s.Query, err)
		}
	})
}
