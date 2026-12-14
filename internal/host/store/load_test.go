package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The tables of these tests: a parent, and a child with a key to it, a
// CHECK, a list of allowed values and a UNIQUE that a NULL may repeat in.
func testTables() []ddl.Table {
	return []ddl.Table{
		{
			Name:       "parents",
			Columns:    []ddl.Column{{Name: "parent_id", Type: ddl.Text, Check: "parent_id <> ''"}},
			PrimaryKey: []string{"parent_id"},
		},
		{
			Name: "children",
			Columns: []ddl.Column{
				{Name: "child_id", Type: ddl.Text},
				{Name: "parent_id", Type: ddl.Text},
				{Name: "kind", Type: ddl.Text, Check: "kind IN ('a', 'b')"},
				{Name: "place", Type: ddl.Text, Nullable: true},
			},
			PrimaryKey:  []string{"child_id"},
			Indexes:     []ddl.Index{{Name: "children_place", Columns: []string{"parent_id", "place"}, Unique: true}},
			ForeignKeys: []ddl.ForeignKey{{Columns: []string{"parent_id"}, Ref: "parents", RefColumns: []string{"parent_id"}}},
		},
	}
}

// A parent may hold one child with no place, which the UNIQUE cannot say.
func onePlaceless() port.TableCheck {
	return port.TableCheck{
		Name:    "a parent holds one child with no place",
		Comment: "The UNIQUE lets NULLs repeat, so it cannot say a parent holds one placeless child.",
		Query:   `SELECT parent_id FROM children WHERE place IS NULL GROUP BY parent_id HAVING COUNT(*) > 1`,
	}
}

func applied(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := open(ctx, "")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := apply(ctx, db, testTables()); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO parents VALUES ('p1')`); err != nil {
		t.Fatalf("plant the parent: %v", err)
	}
	return db
}

func TestTheGoodRowsLoadAndVerify(t *testing.T) {
	t.Parallel()
	db := applied(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO children VALUES ('c1', 'p1', 'a', NULL)`,
		`INSERT INTO children VALUES ('c2', 'p1', 'b', 'here')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := verify(ctx, db, []port.TableCheck{onePlaceless()}); err != nil {
		t.Fatalf("verify of good rows: %v", err)
	}
}

func TestATableRuleRefusesItsBadRow(t *testing.T) {
	t.Parallel()
	for name, q := range map[string]string{
		"CHECK":         `INSERT INTO parents VALUES ('')`,
		"allowed value": `INSERT INTO children VALUES ('c1', 'p1', 'z', NULL)`,
		"primary key":   `INSERT INTO parents VALUES ('p1')`,
		"UNIQUE":        `INSERT INTO children VALUES ('c1', 'p1', 'a', 'here'), ('c2', 'p1', 'b', 'here')`,
		"NOT NULL":      `INSERT INTO children VALUES ('c1', NULL, 'a', NULL)`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := applied(t)
			if _, err := db.ExecContext(context.Background(), q); err == nil {
				t.Fatalf("%s: inserted, want the %s refusal", q, name)
			}
		})
	}
}

func TestVerifyRefusesAKeyThatNamesNoRow(t *testing.T) {
	t.Parallel()
	db := applied(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `INSERT INTO children VALUES ('c1', 'nobody', 'a', NULL)`); err != nil {
		t.Fatalf("plant: %v", err)
	}
	refs, err := ddl.References(testTables())
	if err != nil {
		t.Fatalf("References: %v", err)
	}
	var keys []port.TableCheck
	for _, r := range refs {
		keys = append(keys, port.TableCheck{Name: r.Name, Query: r.Query})
	}
	err = verify(ctx, db, keys)
	if !errors.Is(err, ErrBroken) || !strings.Contains(err.Error(), "children(parent_id) -> parents(parent_id)") {
		t.Fatalf("verify = %v, want ErrBroken naming the key", err)
	}
}

func TestVerifyRefusesARowACheckFinds(t *testing.T) {
	t.Parallel()
	db := applied(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `INSERT INTO children VALUES ('c1', 'p1', 'a', NULL), ('c2', 'p1', 'b', NULL)`); err != nil {
		t.Fatalf("plant: %v", err)
	}
	err := verify(ctx, db, []port.TableCheck{onePlaceless()})
	if !errors.Is(err, ErrBroken) || !strings.Contains(err.Error(), onePlaceless().Name) {
		t.Fatalf("verify = %v, want ErrBroken naming the check", err)
	}
}

func TestATableGoSQLRefusesLeavesNoTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := open(ctx, "")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	bad := append(testTables(), ddl.Table{Name: "Bad Name", Columns: []ddl.Column{{Name: "x", Type: ddl.Text}}})
	if err := apply(ctx, db, bad); err == nil {
		t.Fatal("apply of a table go-sql refuses = nil, want its error")
	}
	var n int64
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.tables`).Scan(&n); err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if n != 0 {
		t.Fatalf("%d tables after a refused apply, want 0", n)
	}
}

func TestLoadFilesRefusesAFileThatNamesNoTableOrABadLineAndKeepsNoRow(t *testing.T) {
	t.Parallel()
	for name, files := range map[string][]model.StoreFile{
		"no table":     {{Name: "ghosts.jsonl", Data: []byte(`{"parent_id":"p1"}` + "\n")}},
		"a bad column": {{Name: "parents.jsonl", Data: []byte(`{"parent_id":"p1"}` + "\n" + `{"nope":"x"}` + "\n")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := applied(t)
			ctx := context.Background()
			err := loadFiles(ctx, db, testTables(), files)
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), files[0].Name) {
				t.Fatalf("loadFiles = %v, want ErrRulebookRefused naming %s", err, files[0].Name)
			}
			var n int64
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM parents`).Scan(&n); err != nil || n != 1 {
				t.Fatalf("parents hold %d rows (%v) after a refused load, want the one planted", n, err)
			}
		})
	}
}
