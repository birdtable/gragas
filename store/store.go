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

const schema = `CREATE TABLE rules (
  id VARCHAR PRIMARY KEY CHECK (id <> ''),
  part VARCHAR NOT NULL,
  concern VARCHAR NOT NULL,
  statement VARCHAR NOT NULL CHECK (statement <> ''),
  strength VARCHAR NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status VARCHAR NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin VARCHAR NOT NULL CHECK (origin IN ('authored', 'migrated')),
  reasoning JSON NOT NULL,
  sources JSON, relations JSON, scope JSON, exemptions JSON, bindings JSON, pairs JSON,
  replaced_by VARCHAR)`

// Store is a DuckDB database holding the rules.
type Store struct{ db *sql.DB }

// Open opens a database: "" is in memory, else the file at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("duckdb", path)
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
