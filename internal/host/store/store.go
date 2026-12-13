// Package store is the one package that touches data and speaks SQL (D15).
// This slice reads and writes the rule files, which are JSON lines (D16): one
// rule a line, one file a concern, under <part>/<concern>.jsonl. The tables'
// schema is SQL constraints (D17).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	_ "github.com/duckdb/duckdb-go/v2" // the driver; the module needs cgo
)

// columns are the rule file's keys in the order a line holds them.
const columns = `id VARCHAR, part VARCHAR, concern VARCHAR, statement VARCHAR, strength VARCHAR, status VARCHAR, origin VARCHAR, reasoning JSON, sources JSON, relations JSON, scope JSON, exemptions JSON, bindings JSON, pairs JSON, replaced_by VARCHAR`

const schema = `CREATE TABLE IF NOT EXISTS rules (
  id VARCHAR PRIMARY KEY CHECK (id <> ''),
  part VARCHAR NOT NULL CHECK (regexp_full_match(part, '[a-z][a-z0-9-]*')),
  concern VARCHAR NOT NULL CHECK (regexp_full_match(concern, '[a-z][a-z0-9-]*')),
  statement VARCHAR NOT NULL CHECK (statement <> ''),
  strength VARCHAR NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status VARCHAR NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin VARCHAR NOT NULL CHECK (origin IN ('authored', 'migrated')),
  reasoning JSON NOT NULL,
  sources JSON, relations JSON, scope JSON, exemptions JSON, bindings JSON, pairs JSON,
  replaced_by VARCHAR)`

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
	for _, ddl := range []string{schema, vocabularySchema, scopeSchema, factSchema, viewSchema} {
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

// literal is SQL text that no caller's string reached: a constant, text made of the
// schema's constants, or what quote made of a string. statement takes only it.
type literal string

// quote is a SQL string literal.
// A name that is not valid text, or holds a NUL, cannot be made safe by
// quoting, so it is refused.
func quote(v string) (literal, error) {
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
		return "", fmt.Errorf("store: %q cannot be a SQL string literal", v)
	}
	return literal("'" + strings.ReplaceAll(v, "'", "''") + "'"), nil
}

// statement joins fixed SQL text with the literals quote made, since a path of read_json and a
// target of COPY cannot be bound parameters.
func statement(parts ...literal) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(string(p))
	}
	return b.String()
}

// Load reads every <part>/<concern>.jsonl under dir into the rules table.
func (s *Store) Load(ctx context.Context, dir string) error {
	glob, err := quote(filepath.ToSlash(filepath.Join(dir, "*", "*.jsonl")))
	if err != nil {
		return err
	}
	// The path of read_json cannot be a bound parameter; quote made it a literal.
	_, err = s.db.ExecContext(ctx, statement(`INSERT INTO rules SELECT * FROM read_json(`, glob, `, format='newline_delimited', columns={`, colStruct(), `})`))
	if err != nil {
		return fmt.Errorf("store: load %s: %w", dir, err)
	}
	return nil
}

// colStruct is columns as read_json's columns argument.
func colStruct() literal {
	var out []string
	for c := range strings.SplitSeq(columns, ", ") {
		name, typ, _ := strings.Cut(c, " ")
		out = append(out, name+": '"+typ+"'")
	}
	return literal(strings.Join(out, ", "))
}

// Write writes every concern back as dir/<part>/<concern>.jsonl, a rule a
// line in the order it was read.
func (s *Store) Write(ctx context.Context, dir string) error {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT part, concern FROM rules ORDER BY part, concern`)
	if err != nil {
		return fmt.Errorf("store: write: %w", err)
	}
	var files [][2]string
	for rows.Next() {
		var f [2]string
		if err := rows.Scan(&f[0], &f[1]); err != nil {
			return errors.Join(fmt.Errorf("store: write: %w", err), closeRows(rows))
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return errors.Join(fmt.Errorf("store: write: %w", err), closeRows(rows))
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Join(dir, f[0]), 0o750); err != nil {
			return fmt.Errorf("store: write %s: %w", f[0], err)
		}
		var lit [3]literal
		for i, v := range []string{f[0], f[1], filepath.ToSlash(filepath.Join(dir, f[0], f[1]+".jsonl"))} {
			if lit[i], err = quote(v); err != nil {
				return err
			}
		}
		// A COPY target cannot be a bound parameter; quote made each value a literal.
		q := statement(`COPY (SELECT `, nameList(), ` FROM rules WHERE part = `, lit[0], ` AND concern = `, lit[1], ` ORDER BY rowid) TO `, lit[2], ` (FORMAT json)`)
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("store: write %s/%s: %w", f[0], f[1], err)
		}
	}
	return nil
}

func nameList() literal {
	var out []string
	for c := range strings.SplitSeq(columns, ", ") {
		n, _, _ := strings.Cut(c, " ")
		out = append(out, n)
	}
	return literal(strings.Join(out, ", "))
}

// Count is the number of rules held.
func (s *Store) Count(ctx context.Context) (n int, err error) {
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM rules`).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count: %w", err)
	}
	return n, nil
}

// Hit is one rule that holds a path.
type Hit struct{ ID, Statement string }

// match is the rules whose scope names the path: scope.paths holds LIKE
// patterns, and a rule with no paths holds every path.
func match(from string) string {
	return `SELECT id, statement FROM ` + from + ` WHERE scope IS NULL OR json_extract(scope, '$.paths') IS NULL OR list_bool_or([? LIKE p FOR p IN from_json(json_extract(scope, '$.paths'), '["VARCHAR"]')]) ORDER BY id`
}

func hits(ctx context.Context, db *sql.DB, from, path string) (out []Hit, err error) {
	rows, err := db.QueryContext(ctx, match(from), path)
	if err != nil {
		return nil, fmt.Errorf("store: explain %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ID, &h.Statement); err != nil {
			return nil, fmt.Errorf("store: explain %s: %w", path, err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: explain %s: %w", path, err)
	}
	return out, nil
}

// ExplainFiles answers which rules hold path by reading the JSON lines under
// dir directly, with no database kept (D19's first case).
func ExplainFiles(ctx context.Context, dir, path string) (out []Hit, err error) {
	db, err := connect("", false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeErr(db)) }()
	glob, err := quote(filepath.ToSlash(filepath.Join(dir, "*", "*.jsonl")))
	if err != nil {
		return nil, err
	}
	return hits(ctx, db, statement(`read_json(`, glob, `, format='newline_delimited', columns={`, colStruct(), `})`), path)
}

// Copy writes the database file at file from the JSON lines under dir: the
// per-version speed copy of the machine cache (D19).
func Copy(ctx context.Context, file, dir string) error {
	s, err := Open(ctx, file)
	if err != nil {
		return err
	}
	if err := s.Load(ctx, dir); err != nil {
		return errors.Join(err, s.Close())
	}
	return s.Close()
}

// ExplainCopy answers which rules hold path from the copy at file, opened
// read-only (D19's second case).
func ExplainCopy(ctx context.Context, file, path string) (out []Hit, err error) {
	db, err := connect(file, true)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeErr(db)) }()
	return hits(ctx, db, "rules", path)
}

// BuildFind adds the --find index to the copy at file: one row for each
// distinct word of a rule's id and statement (lowercase, letters and digits),
// ordered by word, so a lookup reads the one run of rows (D11). It is built
// when the copy is written, not when a word is asked for, and needs no
// extension: the index is a table.
func BuildFind(ctx context.Context, file string) (err error) {
	db, err := connect(file, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeErr(db)) }()
	if _, err := db.ExecContext(ctx, `CREATE OR REPLACE TABLE words AS
		SELECT DISTINCT w AS word, id FROM (
			SELECT id, unnest(regexp_split_to_array(lower(id || ' ' || statement), '[^a-z0-9]+')) AS w FROM rules)
		WHERE w <> '' ORDER BY word`); err != nil {
		return fmt.Errorf("store: build find: %w", err)
	}
	return nil
}

// Find answers --find <words>: the rules that hold every word, by whole word
// or, for a word ending in *, by prefix. It reads the copy at file read-only.
func Find(ctx context.Context, file string, words ...string) (out []string, err error) {
	db, err := connect(file, true)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeErr(db)) }()
	var sel []string
	var args []any
	for _, w := range words {
		w = strings.ToLower(w)
		if p, ok := strings.CutSuffix(w, "*"); ok {
			sel = append(sel, `SELECT id FROM words WHERE word LIKE ?`)
			args = append(args, p+"%")
		} else {
			sel = append(sel, `SELECT id FROM words WHERE word = ?`)
			args = append(args, w)
		}
	}
	if len(sel) == 0 {
		return nil, errors.New("store: find needs a word")
	}
	rows, err := db.QueryContext(ctx, strings.Join(sel, " INTERSECT ")+" ORDER BY id", args...)
	if err != nil {
		return nil, fmt.Errorf("store: find: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: find: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: find: %w", err)
	}
	return out, nil
}
