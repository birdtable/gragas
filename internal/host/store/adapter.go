// Package store is the adapter of the Store port and the one importer of the
// DuckDB driver. It makes the tables it is handed, loads the bytes it is
// handed into them, refuses a load whose rows break a rule of the tables,
// and runs one statement. It holds no table name, no view and no rule of the
// product: those come in with each load.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/go-sql/load"
	_ "github.com/duckdb/duckdb-go/v2" // the driver, registered as "duckdb"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrBroken is the refusal of a load whose rows break a rule of the tables:
// a key that names no row, or a check that found a row.
// It is a refusal of the rulebook itself, so it matches port.ErrRulebookRefused.
var ErrBroken = fmt.Errorf("store: the rows break a rule of the tables: %w", port.ErrRulebookRefused)

// open starts a database at dsn: the empty one in memory when dsn is empty, or
// the file a path names, with the settings after a question mark.
func open(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("duckdb", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("store: open: %w", err), db.Close())
	}
	return db, nil
}

// apply renders tables for DuckDB and makes them in one transaction, so a
// table go-sql refuses leaves no table behind.
func apply(ctx context.Context, db *sql.DB, tables []ddl.Table) (err error) {
	stmts, err := ddl.Render(ddl.DuckDB, tables)
	if err != nil {
		return fmt.Errorf("store: the tables: %w", errors.Join(port.ErrRulebookRefused, err))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: the tables: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("store: the tables: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: the tables: %w", err)
	}
	return nil
}

// loadFiles inserts each file's JSON lines into the table its name gives, the
// base name before ".jsonl", in one transaction: a file that names no table,
// or a line go-sql's load refuses, fails the whole load naming the file, and
// leaves no row behind.
func loadFiles(ctx context.Context, db *sql.DB, tables []ddl.Table, files []model.StoreFile) (err error) {
	if len(files) == 0 {
		return nil
	}
	byName := make(map[string]ddl.Table, len(tables))
	for _, t := range tables {
		byName[t.Name] = t
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: the files: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, f := range files {
		t, ok := byName[strings.TrimSuffix(path.Base(f.Name), ".jsonl")]
		if !ok {
			return fmt.Errorf("store: the file %q names no table: %w", f.Name, port.ErrRulebookRefused)
		}
		if _, err := load.Lines(ctx, tx, ddl.DuckDB, t, f.Data); err != nil {
			return fmt.Errorf("store: the file %q: %w", f.Name, errors.Join(port.ErrRulebookRefused, err))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: the files: %w", err)
	}
	return nil
}

// verify runs every check after the load, the dangling-key queries of the
// tables among them: DuckDB is given no key, so the caller hands each one over
// as a check. It refuses on the first that finds a row, naming it.
func verify(ctx context.Context, db *sql.DB, checks []port.TableCheck) error {
	for _, c := range checks {
		found, err := anyRow(ctx, db, c.Query)
		if err != nil {
			return fmt.Errorf("store: the check %q: %w", c.Name, err)
		}
		if found {
			return fmt.Errorf("%w: the check %q found a row", ErrBroken, c.Name)
		}
	}
	return nil
}

// viewName is what a definition may be called: a lower-case word of letters,
// digits and underscores, so a name from the caller is never SQL text.
var viewName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// define makes each definition a view over the tables, after them, and refuses
// a name that is no word or a query that is not one SELECT.
func define(ctx context.Context, db *sql.DB, definitions []port.Definition) error {
	for _, d := range definitions {
		if !viewName.MatchString(d.Name) {
			return fmt.Errorf("store: the definition %q is not a lower-case word: %w", d.Name, port.ErrRulebookRefused)
		}
		if !oneSelect(d.Query) {
			return fmt.Errorf("store: the definition %q is not one SELECT: %w", d.Name, port.ErrRulebookRefused)
		}
		if _, err := db.ExecContext(ctx, "CREATE VIEW "+d.Name+" AS "+d.Query); err != nil {
			return fmt.Errorf("store: the definition %q: %w", d.Name, errors.Join(port.ErrRulebookRefused, err))
		}
	}
	return nil
}

func anyRow(ctx context.Context, db *sql.DB, query string) (found bool, err error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return false, fmt.Errorf("store: query: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	found = rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("store: rows: %w", err)
	}
	return found, nil
}
