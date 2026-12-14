package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/go-sql/load"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// fileOf names each of the tests' tables' files, as the contract would.
func fileOf() map[string]string {
	return map[string]string{"parents": "parents.jsonl", "children": "children.jsonl"}
}

func file(name, data string) model.StoreFile { return model.StoreFile{Name: name, Data: []byte(data)} }

func countOf(t *testing.T, rb port.Rulebook, table string) int64 {
	t.Helper()
	rows, err := rb.Select(t.Context(), "SELECT count(*) FROM "+table)
	if err != nil || len(rows.Rows) != 1 {
		t.Fatalf("count of %s = %v, %v", table, rows, err)
	}
	return rows.Rows[0][0].(int64)
}

func TestTheFilesOfTheTablesLoadAsRows(t *testing.T) {
	t.Parallel()
	rb, err := New(fileOf()).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`{"parent_id":"p2"}`+"\n"),
		file("children.jsonl", `{"child_id":"c1","parent_id":"p1","kind":"a","place":null}`+"\n"+`{"child_id":"c2","parent_id":"p2","kind":"b"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	if p, c := countOf(t, rb, "parents"), countOf(t, rb, "children"); p != 2 || c != 2 {
		t.Fatalf("rows = %d parents, %d children; want 2 and 2", p, c)
	}
}

func TestATableWithNoFileIsEmpty(t *testing.T) {
	t.Parallel()
	rb, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	if p, c := countOf(t, rb, "parents"), countOf(t, rb, "children"); p != 1 || c != 0 {
		t.Fatalf("rows = %d parents, %d children; want 1 and 0", p, c)
	}
}

func TestAFileNoTableNamesIsRefusedAndLeavesNoRow(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"notes.jsonl", "sub/children.jsonl", "parents.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
				file("parents.jsonl", `{"parent_id":"p1"}`+"\n"),
				file(name, `{"parent_id":"p2"}`+"\n"),
			})
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `"`+name+`"`) {
				t.Fatalf("Load = %v, want a refusal naming %s", err, name)
			}
		})
	}
}

func TestABadLineRefusesTheLoadNamingTheFileAndTheLine(t *testing.T) {
	t.Parallel()
	_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`{"parent_id":7}`+"\n"),
	})
	var line *jsonl.LineError
	if !errors.Is(err, port.ErrRulebookRefused) || !errors.Is(err, load.ErrColumnType) || !errors.As(err, &line) || line.Line != 2 ||
		!strings.Contains(err.Error(), `"parents.jsonl"`) || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("Load = %v, want a refusal of line 2 of parents.jsonl wrapping ErrColumnType", err)
	}
}

func TestARowThatBreaksATableRuleRefusesTheLoad(t *testing.T) {
	t.Parallel()
	_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`{"parent_id":"p1"}`+"\n"),
	})
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("Load of a repeated key = %v, want a refusal of line 2", err)
	}
}

func TestAKeyThatNamesNoRowStillRefusesAfterTheLoad(t *testing.T) {
	t.Parallel()
	refs, err := ddl.References(testTables())
	if err != nil {
		t.Fatalf("References: %v", err)
	}
	var keys []port.TableCheck
	for _, r := range refs {
		keys = append(keys, port.TableCheck{Name: r.Name, Query: r.Query})
	}
	_, err = New(fileOf()).Load(t.Context(), testTables(), keys, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"),
		file("children.jsonl", `{"child_id":"c1","parent_id":"nobody","kind":"a"}`+"\n"),
	})
	if !errors.Is(err, ErrBroken) || !errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load = %v, want ErrBroken", err)
	}
}

func TestTwoFilesOfOneNameAreRefused(t *testing.T) {
	t.Parallel()
	_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"),
		file("parents.jsonl", `{"parent_id":"p2"}`+"\n"),
	})
	if !errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load = %v, want a refusal", err)
	}
}

// identityTables is a table the database numbers: its one Identity column is the key.
func identityTables() []ddl.Table {
	return []ddl.Table{{
		Name:       "events",
		Columns:    []ddl.Column{{Name: "event_id", Type: ddl.Integer, Identity: true}, {Name: "what", Type: ddl.Text}},
		PrimaryKey: []string{"event_id"},
	}}
}

// The Identity column is the database's to number, so a row of a file that
// gives it a value is refused, however the value reads.
func TestARowThatSetsAnIdentityColumnIsRefused(t *testing.T) {
	t.Parallel()
	files := map[string]string{"events": "events.jsonl"}
	for name, data := range map[string]string{
		"a number": `{"event_id":1,"what":"x"}` + "\n",
		"a zero":   `{"event_id":0,"what":"x"}` + "\n",
		"a null":   `{"event_id":null,"what":"x"}` + "\n",
		"a string": `{"event_id":"1","what":"x"}` + "\n",
		"line two": `{"what":"x"}` + "\n" + `{"event_id":2,"what":"y"}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := New(files).Load(t.Context(), identityTables(), nil, nil, []model.StoreFile{file("events.jsonl", data)})
			if !errors.Is(err, port.ErrRulebookRefused) || !errors.Is(err, load.ErrColumnType) || !strings.Contains(err.Error(), "event_id") {
				t.Fatalf("Load = %v, want a refusal wrapping ErrColumnType and naming event_id", err)
			}
		})
	}
}

func TestIdentityRowsThatLeaveTheColumnOutAreNumbered(t *testing.T) {
	t.Parallel()
	rb, err := New(map[string]string{"events": "events.jsonl"}).Load(t.Context(), identityTables(), nil, nil,
		[]model.StoreFile{file("events.jsonl", `{"what":"x"}`+"\n"+`{"what":"y"}`+"\n")})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	rows, err := rb.Select(t.Context(), "SELECT event_id FROM events ORDER BY event_id")
	if err != nil || len(rows.Rows) != 2 || rows.Rows[0][0] == rows.Rows[1][0] {
		t.Fatalf("event_id rows = %v, %v; want two distinct numbers", rows, err)
	}
}

func TestACancelledContextIsNotARefusalOfTheRulebook(t *testing.T) {
	t.Parallel()
	data := []byte("{}\n{}\n")
	for name, err := range map[string]error{
		"cancelled":     &jsonl.LineError{Line: 1, Err: context.Canceled},
		"timed out":     &jsonl.LineError{Line: 1, Err: context.DeadlineExceeded},
		"an I/O fail":   &jsonl.LineError{Line: 1, Err: &duckdb.Error{Type: duckdb.ErrorTypeIO, Msg: "disk"}},
		"bad conn":      &jsonl.LineError{Line: 1, Err: driver.ErrBadConn},
		"conn done":     &jsonl.LineError{Line: 1, Err: sql.ErrConnDone},
		"tx done":       &jsonl.LineError{Line: 1, Err: sql.ErrTxDone},
		"unnamed error": &jsonl.LineError{Line: 1, Err: errors.New("something no one named")},
	} {
		if refusesTheRulebook(err, data) {
			t.Errorf("%s: %v is a refusal of the rulebook, want the engine's own failure", name, err)
		}
	}
	// load reads a number past float64's range, so the re-read must too: a
	// cancel on such a line is the engine's.
	if err := (&jsonl.LineError{Line: 1, Err: context.Canceled}); refusesTheRulebook(err, []byte(`{"n":1e400}`+"\n")) {
		t.Errorf("a cancel on a line holding 1e400: %v is a refusal of the rulebook, want the engine's own failure", err)
	}
	for name, err := range map[string]error{
		"a bad line": &jsonl.LineError{Line: 2, Err: load.ErrColumnType},
		"a key":      &jsonl.LineError{Line: 2, Err: &duckdb.Error{Type: duckdb.ErrorTypeConstraint, Msg: "dup"}},
		"a sentinel": &jsonl.LineError{Line: 2, Err: jsonl.ErrDuplicateName},
		"a cast":     &jsonl.LineError{Line: 2, Err: &duckdb.Error{Type: duckdb.ErrorTypeConversion, Msg: "cast"}},
		"a range":    &jsonl.LineError{Line: 2, Err: &duckdb.Error{Type: duckdb.ErrorTypeOutOfRange, Msg: "range"}},
	} {
		if !refusesTheRulebook(err, data) {
			t.Errorf("%s: %v is not a refusal, want one", name, err)
		}
	}
}

func TestALoadWithACancelledContextAnswersTheContextNotTheRefusal(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := New(fileOf()).Load(ctx, testTables(), nil, nil, []model.StoreFile{file("parents.jsonl", `{"parent_id":"p1"}`+"\n")})
	if !errors.Is(err, context.Canceled) || errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load = %v, want context.Canceled and no refusal", err)
	}
}

func TestTheReopenedHandleRefusesAWrite(t *testing.T) {
	t.Parallel()
	rb, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{file("parents.jsonl", `{"parent_id":"p1"}`+"\n")})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	// go-sql's guarded runner is the reopened handle: it opens the file read
	// only, and a write inside a WITH, which its one-SELECT check passes, is
	// refused by that read-only database.
	for _, stmt := range []string{
		`INSERT INTO parents VALUES ('p9')`, `DELETE FROM parents`, `CREATE TABLE extra (a INTEGER)`,
		`WITH d AS (DELETE FROM parents RETURNING parent_id) SELECT * FROM d`,
	} {
		if _, err := rb.Select(t.Context(), stmt); err == nil {
			t.Errorf("%s ran on the reopened handle, want it refused", stmt)
		}
	}
	if n := countOf(t, rb, "parents"); n != 1 {
		t.Fatalf("parents hold %d rows after the refused writes, want 1", n)
	}
}

func TestALineThatIsNotJSONIsRefusedNamingTheFile(t *testing.T) {
	t.Parallel()
	_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`not json at all`+"\n"),
	})
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `"parents.jsonl"`) {
		t.Fatalf("Load = %v, want a refusal naming parents.jsonl", err)
	}
}

func TestALineWithACarriageReturnOrBadUTF8IsRefused(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"CRLF":           `{"parent_id":"p1"}` + "\r\n",
		"bad UTF-8":      `{"parent_id":"p` + "\xff" + `"}` + "\n",
		"lone surrogate": `{"parent_id":"\ud800"}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := New(fileOf()).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{file("parents.jsonl", data)})
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `"parents.jsonl"`) {
				t.Fatalf("Load = %v, want a refusal naming parents.jsonl", err)
			}
		})
	}
}
