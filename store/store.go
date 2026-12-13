// Package store is the one package that touches data and speaks SQL (D15).
// This slice reads and writes the rule files, which are JSON lines (D16): one
// rule a line, one file a concern, under <part>/<concern>.jsonl. The tables'
// schema is SQL constraints (D17).
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	return sql.Open("duckdb", file+"?"+opts)
}

// Store is a DuckDB database holding the rules.
type Store struct{ db *sql.DB }

// Open opens a database: "" is in memory, else the file at path.
func Open(path string) (*Store, error) {
	db, err := connect(path, false)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: schema: %w", err)
	}
	return &Store{db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// quote is a SQL string literal.
func quote(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }

// Load reads every <part>/<concern>.jsonl under dir into the rules table.
func (s *Store) Load(dir string) error {
	glob := filepath.ToSlash(filepath.Join(dir, "*", "*.jsonl"))
	_, err := s.db.Exec(`INSERT INTO rules SELECT * FROM read_json(` + quote(glob) + `, format='newline_delimited', columns={` + colStruct() + `})`)
	if err != nil {
		return fmt.Errorf("store: load %s: %w", dir, err)
	}
	return nil
}

// colStruct is columns as read_json's columns argument.
func colStruct() string {
	var out []string
	for _, c := range strings.Split(columns, ", ") {
		name, typ, _ := strings.Cut(c, " ")
		out = append(out, name+": '"+typ+"'")
	}
	return strings.Join(out, ", ")
}

// Write writes every concern back as dir/<part>/<concern>.jsonl, a rule a
// line in the order it was read.
func (s *Store) Write(dir string) error {
	rows, err := s.db.Query(`SELECT DISTINCT part, concern FROM rules ORDER BY part, concern`)
	if err != nil {
		return err
	}
	var files [][2]string
	for rows.Next() {
		var f [2]string
		if err := rows.Scan(&f[0], &f[1]); err != nil {
			rows.Close()
			return err
		}
		files = append(files, f)
	}
	rows.Close()
	for _, f := range files {
		if err := os.MkdirAll(filepath.Join(dir, f[0]), 0o755); err != nil {
			return err
		}
		to := filepath.ToSlash(filepath.Join(dir, f[0], f[1]+".jsonl"))
		q := `COPY (SELECT ` + strings.Join(names(), ", ") + ` FROM rules WHERE part = ` + quote(f[0]) + ` AND concern = ` + quote(f[1]) + ` ORDER BY rowid) TO ` + quote(to) + ` (FORMAT json)`
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("store: write %s/%s: %w", f[0], f[1], err)
		}
	}
	return nil
}

func names() []string {
	var out []string
	for _, c := range strings.Split(columns, ", ") {
		n, _, _ := strings.Cut(c, " ")
		out = append(out, n)
	}
	return out
}

// Count is the number of rules held.
func (s *Store) Count() (n int, err error) {
	err = s.db.QueryRow(`SELECT count(*) FROM rules`).Scan(&n)
	return
}

// Hit is one rule that holds a path.
type Hit struct{ ID, Statement string }

// match is the rules whose scope names the path: scope.paths holds LIKE
// patterns, and a rule with no paths holds every path.
func match(from string) string {
	return `SELECT id, statement FROM ` + from + ` WHERE scope IS NULL OR json_extract(scope, '$.paths') IS NULL OR list_bool_or([? LIKE p FOR p IN from_json(json_extract(scope, '$.paths'), '["VARCHAR"]')]) ORDER BY id`
}

func hits(db *sql.DB, from, path string) ([]Hit, error) {
	rows, err := db.Query(match(from), path)
	if err != nil {
		return nil, fmt.Errorf("store: explain %s: %w", path, err)
	}
	defer rows.Close()
	var out []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ID, &h.Statement); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ExplainFiles answers which rules hold path by reading the JSON lines under
// dir directly, with no database kept (D19's first case).
func ExplainFiles(dir, path string) ([]Hit, error) {
	db, err := connect("", false)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	glob := filepath.ToSlash(filepath.Join(dir, "*", "*.jsonl"))
	return hits(db, `read_json(`+quote(glob)+`, format='newline_delimited', columns={`+colStruct()+`})`, path)
}

// Copy writes the database file at file from the JSON lines under dir: the
// per-version speed copy of the machine cache (D19).
func Copy(file, dir string) error {
	s, err := Open(file)
	if err != nil {
		return err
	}
	if err := s.Load(dir); err != nil {
		s.Close()
		return err
	}
	return s.Close()
}

// ExplainCopy answers which rules hold path from the copy at file, opened
// read-only (D19's second case).
func ExplainCopy(file, path string) ([]Hit, error) {
	db, err := connect(file, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return hits(db, "rules", path)
}

// BuildFind adds the --find index to the copy at file: one row for each
// distinct word of a rule's id and statement (lowercase, letters and digits),
// ordered by word, so a lookup reads the one run of rows (D11). It is built
// when the copy is written, not when a word is asked for, and needs no
// extension: the index is a table.
func BuildFind(file string) error {
	db, err := connect(file, false)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`CREATE OR REPLACE TABLE words AS
		SELECT DISTINCT w AS word, id FROM (
			SELECT id, unnest(regexp_split_to_array(lower(id || ' ' || statement), '[^a-z0-9]+')) AS w FROM rules)
		WHERE w <> '' ORDER BY word`)
	return err
}

// Find answers --find <words>: the rules that hold every word, by whole word
// or, for a word ending in *, by prefix. It reads the copy at file read-only.
func Find(file string, words ...string) ([]string, error) {
	db, err := connect(file, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()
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
		return nil, fmt.Errorf("store: find needs a word")
	}
	rows, err := db.Query(strings.Join(sel, " INTERSECT ")+" ORDER BY id", args...)
	if err != nil {
		return nil, fmt.Errorf("store: find: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
