package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/go-sql/load"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// parents are the lines of n parents, the line bad (1-based, 0 for none) a
// copy of the first, which the key refuses.
func parents(n, bad int) []byte {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		id := i
		if i == bad {
			id = 1
		}
		fmt.Fprintf(&b, `{"parent_id":"p%d"}`+"\n", id)
	}
	return []byte(b.String())
}

// parentsData is a load of data into the parents of db.
func parentsData(db *sql.DB, data []byte) tableData {
	return tableData{db, testTables(), fileOf(), map[string][]byte{"parents.jsonl": data}, nil}
}

// tablesIn is an open database that holds the tests' tables, empty.
func tablesIn(t *testing.T) *sql.DB {
	t.Helper()
	db, err := open(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := apply(t.Context(), db, testTables()); err != nil {
		t.Fatal(err)
	}
	return db
}

// counted is a loader that counts its calls and then does what of does.
func counted(calls *int, of loader) loader {
	return func(ctx context.Context, tx *sql.Tx, d ddl.Dialect, t ddl.Table, data []byte) (int, error) {
		*calls++
		return of(ctx, tx, d, t, data)
	}
}

// refusedChunk is what load.Bulk answers for rows the database refuses: a
// range of lines, and no line of its own.
func refusedChunk(context.Context, *sql.Tx, ddl.Dialect, ddl.Table, []byte) (int, error) {
	return 0, &load.ChunkError{First: 1, Last: 100, Err: &duckdb.Error{Type: duckdb.ErrorTypeConstraint, Msg: "duplicate key"}}
}

func parentsIn(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM parents").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestARefusedLoadIsReadAgainRowByRow: a row the fast loader refuses, in the
// middle or at the end of a chunk, is named by the file and the line the row
// by row loader says, and a good file is read by the fast loader alone.
// Risk: the refusal names no line, or every load is made twice.
func TestARefusedLoadIsReadAgainRowByRow(t *testing.T) {
	t.Parallel()
	for name, bad := range map[string]int{"good": 0, "the middle of a chunk": 150, "the end of a chunk": 200} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := tablesIn(t)
			data := parents(250, bad)
			var fast, exact int
			err := loadTwice(t.Context(), parentsData(db, data), counted(&fast, load.Bulk), counted(&exact, load.Lines))
			if bad == 0 {
				if err != nil || fast != 1 || exact != 0 || parentsIn(t, db) != 250 {
					t.Fatalf("err %v, fast %d, exact %d; want one load", err, fast, exact)
				}
				return
			}
			want := fmt.Sprintf(": line %d was not loaded", bad)
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `"parents.jsonl"`) || !strings.Contains(err.Error(), want) || exact != 1 {
				t.Fatalf("err %v, exact %d; want a refusal that says %q", err, exact, want)
			}
			if n := parentsIn(t, db); n != 0 {
				t.Fatalf("%d rows kept of a refused load", n)
			}
		})
	}
}

// TestWhatTheRowByRowLoaderSaysIsTheResult: when it takes what the fast one
// refused, its rows are kept, and none of the fast one's.
// Risk: the rows of the two loads are both kept, or the first refusal stands.
func TestWhatTheRowByRowLoaderSaysIsTheResult(t *testing.T) {
	t.Parallel()
	db := tablesIn(t)
	insertsThenRefuses := func(ctx context.Context, tx *sql.Tx, d ddl.Dialect, tb ddl.Table, data []byte) (int, error) {
		if _, err := load.Lines(ctx, tx, d, tb, data); err != nil {
			return 0, err
		}
		return refusedChunk(ctx, tx, d, tb, data)
	}
	err := loadTwice(t.Context(), parentsData(db, parents(3, 0)), insertsThenRefuses, load.Lines)
	if err != nil || parentsIn(t, db) != 3 {
		t.Fatalf("err %v, %d rows; want the 3 rows of the second load", err, parentsIn(t, db))
	}
}

// TestAFailureThatIsNoRefusedRowMakesNoSecondLoad: a cancel or the engine's
// own failure comes back at once.
// Risk: a cancelled run loads the whole rulebook again, row by row.
func TestAFailureThatIsNoRefusedRowMakesNoSecondLoad(t *testing.T) {
	t.Parallel()
	for name, failure := range map[string]error{
		"cancelled": context.Canceled,
		"the disk":  &duckdb.Error{Type: duckdb.ErrorTypeIO, Msg: "disk full"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var exact int
			fails := func(context.Context, *sql.Tx, ddl.Dialect, ddl.Table, []byte) (int, error) { return 0, failure }
			err := loadTwice(t.Context(), parentsData(tablesIn(t), parents(1, 0)), fails, counted(&exact, load.Lines))
			if !errors.Is(err, failure) || errors.Is(err, port.ErrRulebookRefused) || exact != 0 {
				t.Fatalf("err %v, exact %d; want the failure and no second load", err, exact)
			}
		})
	}
}

// TestARefusedLineOfAJoinedFileIsSaidInItsOwnFile: a file joined from two is
// refused at the file and line the refused line came from, for a line the
// loader refuses and for one that ends in CR LF.
// Risk: a finding names a file no folder holds, at a line counted through the
// join.
func TestARefusedLineOfAJoinedFileIsSaidInItsOwnFile(t *testing.T) {
	t.Parallel()
	from := []model.FileLines{{Path: "a/one.jsonl", Lines: 3}, {Path: "b/two.jsonl", Lines: 3}}
	db := tablesIn(t)
	data := parents(6, 5)
	in := parentsData(db, data)
	in.handed = map[string]model.StoreFile{"parents.jsonl": {Name: "parents.jsonl", Data: data, From: from}}
	err := loadTwice(t.Context(), in, load.Bulk, load.Lines)
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `the file "b/two.jsonl": the store refuses what it was handed: line 2 was not loaded`) {
		t.Errorf("err %v, want line 2 of b/two.jsonl", err)
	}
	ends := []byte(strings.Replace(string(parents(6, 0)), `"p4"}`+"\n", `"p4"}`+"\r\n", 1))
	_, err = filesByName(testTables(), fileOf(), []model.StoreFile{{Name: "parents.jsonl", Data: ends, From: from}})
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `the file "b/two.jsonl" ends its lines in CR LF`) {
		t.Errorf("err %v, want the CR LF said of b/two.jsonl", err)
	}
}
