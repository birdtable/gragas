package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/birdtable/go-sql/ddl"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func loaded(t *testing.T) port.Rulebook {
	t.Helper()
	rb, err := New(nil, nil).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	return rb
}

func TestASelectAnswersTheCellsThePortNames(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	got, err := rb.Select(t.Context(), `SELECT count(*) AS n, 'a' AS s, ? AS p, NULL AS z, 1.5 AS f, true AS b FROM parents`, "bound")
	want := model.StoreRows{
		Columns: []string{"n", "s", "p", "z", "f", "b"},
		Rows:    [][]any{{int64(0), "a", "bound", nil, 1.5, true}},
	}
	if err != nil || !reflect.DeepEqual(got, want) || got.Check() != nil {
		t.Fatalf("Select = %v, %v; want %v", got, err, want)
	}
}

func TestASelectOfNoRowsAnswersItsColumns(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	got, err := rb.Select(t.Context(), `SELECT parent_id FROM parents`)
	if err != nil || !reflect.DeepEqual(got.Columns, []string{"parent_id"}) || len(got.Rows) != 0 {
		t.Fatalf("Select = %v, %v; want the column and no rows", got, err)
	}
}

func TestSelectRefusesWhatIsNotOneSelect(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	for _, q := range []string{
		"DELETE FROM parents",
		"DROP TABLE parents",
		"INSERT INTO parents VALUES ('x')",
		"ATTACH 'x.db' AS x",
		"SELECT 1; DROP TABLE parents",
		"PRAGMA table_info('parents')",
		"PRAGMA database_list",
		"SELECT * FROM read_csv('x.csv')",
		"SELECT * FROM read_json('x.json')",
		"SELECT * FROM read_parquet('x.parquet')",
		"SELECT content FROM read_text('x.txt')",
		"SELECT * FROM glob('*')",
		"",
	} {
		if _, err := rb.Select(t.Context(), q); !errors.Is(err, port.ErrNotSelect) {
			t.Errorf("Select(%q) error = %v, want ErrNotSelect", q, err)
		}
	}
}

func TestACloseRemovesTheFolderAndEveryCallAfterIsClosed(t *testing.T) {
	t.Parallel()
	rb := loaded(t).(*rulebook)
	if _, err := os.Stat(rb.dir); err != nil {
		t.Fatalf("the private folder before Close: %v", err)
	}
	if err := rb.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if _, err := os.Stat(rb.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder after Close: %v, want it gone", err)
	}
	if err := rb.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
	if _, err := rb.Select(t.Context(), `SELECT 1`); !errors.Is(err, port.ErrClosed) {
		t.Errorf("Select after Close = %v, want ErrClosed", err)
	}
}

func TestALoadRefusesNoTablesAndACancelledContext(t *testing.T) {
	t.Parallel()
	if _, err := New(nil, nil).Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
		t.Errorf("Load of no tables = %v, want ErrRulebookRefused", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := New(nil, nil).Load(ctx, testTables(), nil, nil, nil)
	if !errors.Is(err, context.Canceled) || errors.Is(err, port.ErrRulebookRefused) {
		t.Errorf("Load on a cancelled context = %v, want context.Canceled and not ErrRulebookRefused", err)
	}
}

func TestABrokenRuleAndATableGoSQLRefusesAreRefusalsOfTheRulebook(t *testing.T) {
	t.Parallel()
	if !errors.Is(ErrBroken, port.ErrRulebookRefused) {
		t.Error("ErrBroken does not match ErrRulebookRefused")
	}
	bad := []ddl.Table{{Name: "Bad Name", Columns: []ddl.Column{{Name: "x", Type: ddl.Text}}}}
	if _, err := New(nil, nil).Load(t.Context(), bad, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
		t.Errorf("Load of a table go-sql refuses = %v, want ErrRulebookRefused", err)
	}
}

func TestADefinitionIsAViewOverTheTablesAndOnlyOneSelectIsTaken(t *testing.T) {
	t.Parallel()
	good := port.Definition{Name: "all_parents", Query: "SELECT parent_id FROM parents"}
	rb, err := New(nil, nil).Load(t.Context(), testTables(), nil, []port.Definition{good}, nil)
	if err != nil {
		t.Fatalf("Load with a definition: %v", err)
	}
	defer func() { _ = rb.Close() }()
	if _, err := rb.Select(t.Context(), "SELECT count(*) FROM all_parents"); err != nil {
		t.Errorf("Select over the view: %v", err)
	}
	for name, d := range map[string]port.Definition{
		"a drop":       {Name: "v", Query: "DROP TABLE parents"},
		"two":          {Name: "v", Query: "SELECT 1; SELECT 2"},
		"a pragma":     {Name: "v", Query: "PRAGMA database_list"},
		"a file read":  {Name: "v", Query: "SELECT * FROM read_csv('x.csv')"},
		"a bad name":   {Name: "v; DROP TABLE parents", Query: "SELECT 1"},
		"a capital":    {Name: "View", Query: "SELECT 1"},
		"a missing id": {Name: "v", Query: "SELECT * FROM nothing_here"},
	} {
		if _, err := New(nil, nil).Load(t.Context(), testTables(), nil, []port.Definition{d}, nil); !errors.Is(err, port.ErrRulebookRefused) {
			t.Errorf("Load with %s = %v, want ErrRulebookRefused", name, err)
		}
	}
	// A write inside a WITH passes query.OneSelect. Its Load is refused, or
	// it changes no row, neither as the view is made nor as it is read.
	// Which error refuses it is left loose.
	for name, q := range map[string]string{
		"a WITH that deletes": "WITH d AS (DELETE FROM parents RETURNING parent_id) SELECT * FROM d",
		"a WITH that inserts": "WITH i AS (INSERT INTO parents VALUES ('p9') RETURNING parent_id) SELECT * FROM i",
	} {
		rb, err := New(fileOf(), nil).Load(t.Context(), testTables(), nil, []port.Definition{{Name: "v", Query: q}}, []model.StoreFile{
			file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`{"parent_id":"p2"}`+"\n"),
		})
		if err != nil {
			continue
		}
		if n := countOf(t, rb, "parents"); n != 2 {
			t.Errorf("Load with %s: %d parents after Load, want 2", name, n)
		}
		_, _ = rb.Select(t.Context(), "SELECT * FROM v")
		if n := countOf(t, rb, "parents"); n != 2 {
			t.Errorf("Load with %s: %d parents after a Select of the view, want 2", name, n)
		}
		_ = rb.Close()
	}
}

// query.OneSelect names no file function, so the writing handle's
// enable_external_access=false is what refuses a definition that reads a file
// of the host. The file is real and readable: a refusal for any other cause
// than the lockdown, a missing file among them, is not the permission error.
func TestADefinitionThatReadsAFileIsRefusedByTheWritersLockdown(t *testing.T) {
	t.Parallel()
	csv := filepath.Join(t.TempDir(), "outside.csv")
	if err := os.WriteFile(csv, []byte("secret\nfound\n"), 0o600); err != nil {
		t.Fatalf("write the outside file: %v", err)
	}
	for name, q := range map[string]string{
		"read_csv": "SELECT * FROM read_csv(" + sqlText(csv) + ")",
		"glob":     "SELECT * FROM glob(" + sqlText(csv) + ")",
	} {
		d := port.Definition{Name: "v", Query: q}
		rb, err := New(nil, nil).Load(t.Context(), testTables(), nil, []port.Definition{d}, nil)
		if err == nil {
			_ = rb.Close()
			t.Errorf("Load with a %s definition = a rulebook, <nil>; want a refusal", name)
			continue
		}
		if !errors.Is(err, port.ErrRulebookRefused) || !refusedByEngine(err) {
			t.Errorf("Load with a %s definition = %v, want ErrRulebookRefused from the engine's permission refusal", name, err)
		}
	}
}
