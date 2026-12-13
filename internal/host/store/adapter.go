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
	"strings"

	"github.com/birdtable/go-sql/ddl"
	_ "github.com/duckdb/duckdb-go/v2" // the driver, registered as "duckdb"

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

// verify runs every key of tables, which DuckDB is given none of, and every
// check, after the load. It refuses on the first that finds a row, naming it.
func verify(ctx context.Context, db *sql.DB, tables []ddl.Table, checks []port.TableCheck) error {
	refs, err := ddl.References(tables)
	if err != nil {
		return fmt.Errorf("store: the keys: %w", err)
	}
	for _, r := range refs {
		var n int64
		if err := db.QueryRowContext(ctx, r.Query).Scan(&n); err != nil {
			return fmt.Errorf("store: the key %s: %w", r.Name, err)
		}
		if n != 0 {
			return fmt.Errorf("%w: the key %s: %d rows name no row", ErrBroken, r.Name, n)
		}
	}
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

func anyRow(ctx context.Context, db *sql.DB, query string) (found bool, err error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	found = rows.Next()
	return found, rows.Err()
}

// define makes each definition as a view over the tables, after them. A query
// that is not one SELECT, or reads what is not there, is the rulebook's fault.
func define(ctx context.Context, db *sql.DB, definitions []port.Definition) error {
	for _, d := range definitions {
		q := strings.TrimSpace(d.Query)
		if d.Name == "" || !strings.HasPrefix(strings.ToUpper(q), "SELECT") || strings.Contains(q, ";") {
			return fmt.Errorf("store: the definition %q is not one SELECT: %w", d.Name, port.ErrRulebookRefused)
		}
		name := `"` + strings.ReplaceAll(d.Name, `"`, `""`) + `"`
		if _, err := db.ExecContext(ctx, "CREATE VIEW "+name+" AS "+q); err != nil {
			return fmt.Errorf("store: the definition %q: %w", d.Name, errors.Join(port.ErrRulebookRefused, err))
		}
	}
	return nil
}
