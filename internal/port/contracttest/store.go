package contracttest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StoreSetup is the Store under test, the tables, checks and files it is handed,
// and the rows it answers: the one query Query with its Params. Every adapter
// is seeded with the same rows, so the same suite runs on each.
type StoreSetup struct {
	S port.Store
	// Tables and Checks are the definitions, and Files the bytes of the files.
	Tables      []ddl.Table
	Checks      []port.TableCheck
	Definitions []port.Definition
	Files       []model.StoreFile
	// Query is a SELECT with one placeholder, Params binds it, and Rows is its answer.
	Query  string
	Params []any
	Rows   model.StoreRows
}

// StoreMaker makes the setup for one subtest.
type StoreMaker func(t *testing.T) StoreSetup

// Store runs the Store suite against the port build answers.
func Store(t *testing.T, build StoreMaker) {
	t.Helper()
	storeSelect(t, build)
	storeRefusals(t, build)
	storeLoad(t, build)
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
			"DELETE FROM t",
			"DROP TABLE t",
			"INSERT INTO t VALUES (1)",
			"ATTACH 'x.db' AS x",
			"SELECT 1; DROP TABLE t",
			"PRAGMA table_info('t')",
			"PRAGMA database_list",
			"SELECT * FROM read_csv('x.csv')",
			"SELECT * FROM read_json('x.json')",
			"SELECT * FROM read_parquet('x.parquet')",
			"SELECT content FROM read_text('x.txt')",
			"SELECT * FROM glob('*')",
		} {
			if _, err := rb.Select(t.Context(), q); !errors.Is(err, port.ErrNotSelect) {
				t.Errorf("Select(%q) error = %v, want ErrNotSelect", q, err)
			}
		}
	})
	// A write inside a WITH is refused and changes no row. The read-only
	// database is the guard today: go-sql's one-SELECT check takes the
	// statement for one SELECT, so the error is the database's and not yet
	// ErrNotSelect. When go-sql's check refuses it, this asks ErrNotSelect.
	t.Run("Select refuses a write inside a WITH and changes no row", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		for _, q := range []string{
			"WITH d AS (DELETE FROM t RETURNING c) SELECT * FROM d",
			"WITH i AS (INSERT INTO t VALUES (1) RETURNING 1) SELECT * FROM i",
		} {
			if got, err := rb.Select(t.Context(), q); err == nil {
				t.Errorf("Select(%q) = %v, <nil>; want a refusal (ErrNotSelect waits for go-sql's one-SELECT check to refuse a write inside a WITH)", q, got)
			}
		}
		if got, err := rb.Select(t.Context(), s.Query, s.Params...); err != nil || !reflect.DeepEqual(got, s.Rows) {
			t.Errorf("Select(%q, %v) after the refused writes = %v, %v; want %v", s.Query, s.Params, got, err, s.Rows)
		}
	})
}

func storeLoad(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("Load refuses no tables", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb, err := s.S.Load(t.Context(), nil, s.Checks, s.Definitions, s.Files)
		if err == nil {
			if cerr := rb.Close(); cerr != nil {
				t.Errorf("Close() = %v", cerr)
			}
			t.Errorf("Load(no tables) error = <nil>, want an error")
		} else if !errors.Is(err, port.ErrRulebookRefused) {
			t.Errorf("Load(no tables) error = %v, want one that matches ErrRulebookRefused", err)
		}
	})
	t.Run("Load refuses a definition that is not one SELECT", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb, err := s.S.Load(t.Context(), s.Tables, s.Checks, []port.Definition{{Name: "bad", Query: "DROP TABLE t"}}, s.Files)
		if err == nil {
			if cerr := rb.Close(); cerr != nil {
				t.Errorf("Close() = %v", cerr)
			}
			t.Errorf("Load(a definition that writes) error = <nil>, want an error")
		}
	})
}

func storeOwnership(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("an answer is the caller's to change", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		rb := mustLoad(t, s)
		first, err := rb.Select(t.Context(), s.Query, s.Params...)
		if err != nil || len(first.Rows) == 0 || len(first.Rows[0]) == 0 {
			t.Fatalf("Select(%q) = %v, %v: nothing to change", s.Query, first, err)
		}
		first.Rows[0][0] = "changed"
		again, err := rb.Select(t.Context(), s.Query, s.Params...)
		if err != nil || !reflect.DeepEqual(again, s.Rows) {
			t.Errorf("Select(%q) after a change = %v, %v; want %v", s.Query, again, err, s.Rows)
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
	})
}

func storeCancelled(t *testing.T, build StoreMaker) {
	t.Helper()
	t.Run("a cancelled context is refused", func(t *testing.T) {
		t.Parallel()
		s := build(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := s.S.Load(ctx, s.Tables, s.Checks, s.Definitions, s.Files); !errors.Is(err, context.Canceled) {
			t.Errorf("Load(cancelled) error = %v, want context.Canceled", err)
		} else if errors.Is(err, port.ErrRulebookRefused) {
			t.Errorf("Load(cancelled) error = %v, is a refusal of the rulebook, want the engine's own error", err)
		}
	})
}

func mustLoad(t *testing.T, s StoreSetup) port.Rulebook {
	t.Helper()
	rb, err := s.S.Load(t.Context(), s.Tables, s.Checks, s.Definitions, s.Files)
	if err != nil {
		t.Fatalf("Load = %v", err)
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
