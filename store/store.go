// Package store is the one package that touches data and speaks SQL (D15).
// It reads and writes the rulebook's files, which are JSON lines (D16): one
// rule a line, one file a concern, under <part>/<concern>.jsonl, and the table
// files beside them. The tables' schema is SQL constraints (D17).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "github.com/duckdb/duckdb-go/v2" // the driver; the module needs cgo
)

// connect opens the database at file ("" is in memory), with extensions neither
// installed nor loaded on their own: nothing is fetched from the network by a
// name in a query, and an extension is there only when it is vendored. A
// read-only open leaves the file as it is.
func connect(file string, readOnly bool) (*sql.DB, error) {
	opts := "autoinstall_known_extensions=false&autoload_known_extensions=false"
	if readOnly {
		opts += "&access_mode=read_only"
	}
	db, err := sql.Open("duckdb", file+"?"+opts)
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", file, err)
	}
	return db, nil
}

// Store is a DuckDB database holding the rules.
type Store struct{ db *sql.DB }

// Open opens a database: "" is in memory, else the file at path.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := connect(path, false)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, ddl := range []string{ruleSchema, vocabularySchema, scopeSchema, factSchema, viewSchema} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return nil, errors.Join(fmt.Errorf("store: schema: %w", err), closeErr(db))
		}
	}
	return &Store{db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return closeErr(s.db) }

// closeErr closes db and names the close in its error.
func closeErr(db *sql.DB) error {
	if err := db.Close(); err != nil {
		return fmt.Errorf("store: close: %w", err)
	}
	return nil
}

// closeRows closes rows and names the close in its error.
func closeRows(rows *sql.Rows) error {
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close rows: %w", err)
	}
	return nil
}
