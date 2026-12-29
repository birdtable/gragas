// Package store is the adapter of the Store port and the one importer of the
// DuckDB driver. It makes the tables it is handed, loads the bytes it is
// handed into them, refuses a load whose rows break a rule of the tables,
// and runs one statement. It holds no table name, no view and no rule of the
// product: those come in with each load.
package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/go-sql/load"
	"github.com/birdtable/go-sql/query"
	"github.com/duckdb/duckdb-go/v2" // the driver, registered as "duckdb"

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
func apply(ctx context.Context, db *sql.DB, tables []ddl.Table) error {
	stmts, err := ddl.Render(ddl.DuckDB, tables)
	if err != nil {
		return fmt.Errorf("store: the tables: %w: %w", port.ErrRulebookRefused, err)
	}
	return runAll(ctx, db, "the tables", stmts)
}

// runAll runs stmts in order in one transaction, so a statement that fails
// leaves nothing of the ones before it. what names them in an error.
func runAll(ctx context.Context, db *sql.DB, what string, stmts []string) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: %s: %w", what, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("store: %s: %w", what, refusedRow(s, err))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: %s: %w", what, err)
	}
	return nil
}

// refusedRow is err, a statement that failed. Where a key or another constraint
// of a table refused what s writes into it, the rulebook's rows are at fault,
// said by the table and never in the database's words, which quote the row.
func refusedRow(s string, err error) error {
	into, inserts := strings.CutPrefix(s, "INSERT INTO ")
	de, ofDB := errors.AsType[*duckdb.Error](err)
	if !inserts || !ofDB || de.Type != duckdb.ErrorTypeConstraint {
		return err
	}
	table, _, _ := strings.Cut(into, " ")
	return fmt.Errorf("%w: %w", port.ErrRulebookRefused, &unsaidError{where: "a row of " + table, why: whyNotLoaded(err), err: err, unplaced: true})
}

// filesByName is the handed files by name, refused when one is handed twice or
// when no table names it: an unknown file is a fault, never skipped.
func filesByName(tables []ddl.Table, tableFiles map[string]string, files []model.StoreFile) (map[string][]byte, error) {
	named := make(map[string]bool, len(tables))
	for _, t := range tables {
		if name, ok := tableFiles[t.Name]; ok {
			named[name] = true
		}
	}
	byName := make(map[string][]byte, len(files))
	for _, f := range files {
		if _, dup := byName[f.Name]; dup {
			return nil, fmt.Errorf("store: the file %q is handed twice: %w", f.Name, port.ErrRulebookRefused)
		}
		if !named[f.Name] {
			return nil, fmt.Errorf("store: the file %q names no table: %w", f.Name, port.ErrRulebookRefused)
		}
		if i := bytes.Index(f.Data, []byte("\r\n")); i >= 0 {
			name, _ := f.Place(bytes.Count(f.Data[:i], []byte("\n")) + 1)
			return nil, crlfRefusal(name)
		}
		byName[f.Name] = f.Data
	}
	return byName, nil
}

// refusesTheRulebook: a failure of load.Lines is refused when jsonl.Reader refuses its line read again, it is a load or jsonl
// sentinel, or it is a DuckDB constraint, conversion or range error; anything else is the engine's and passes through as it is.
func refusesTheRulebook(err error, data []byte) bool {
	if de, ok := errors.AsType[*duckdb.Error](err); ok {
		return de.Type == duckdb.ErrorTypeConstraint || de.Type == duckdb.ErrorTypeConversion || de.Type == duckdb.ErrorTypeOutOfRange
	}
	for _, sentinel := range []error{
		load.ErrUnknownColumn, load.ErrMissingColumn, load.ErrColumnType,
		jsonl.ErrDuplicateName, jsonl.ErrBlankLine, jsonl.ErrNotObject,
		jsonl.ErrNotCanonical, jsonl.ErrLineTooLong, jsonl.ErrInexactInteger,
	} {
		if errors.Is(err, sentinel) {
			return true
		}
	}
	// A line the reader refuses (not JSON, a CR, bad UTF-8, a lone surrogate)
	// is the file's fault, and the engine's is not: the line is read again by
	// the same reader, so the set is exactly jsonl's rules. Each value stays
	// raw, as load's jsontext.Value does: an any would refuse a number load
	// takes (1e400). jsontext itself is canon's alone (layers.yaml).
	if line, ok := errors.AsType[*jsonl.LineError](err); ok {
		lines := bytes.Split(data, []byte("\n"))
		if line.Line < 1 || line.Line > len(lines) {
			return false
		}
		var row map[string]json.RawMessage
		again := jsonl.NewReader(bytes.NewReader(append(slices.Clone(lines[line.Line-1]), '\n')))
		return again.Next(&row) != nil
	}
	return false
}

// loader makes each line of data a row of t in tx, as load.Lines does.
type loader func(ctx context.Context, tx *sql.Tx, d ddl.Dialect, t ddl.Table, data []byte) (int, error)

// loadFiles reads each table's file into it, in one transaction, so a file with
// a bad line leaves no row of any. A table's file is the one tableFiles names
// for it, found by the name of a StoreFile at the folder root; the bytes are all
// the adapter reads, never a path. A table with no entry or no file is empty,
// and a file no table names is refused, never skipped. Each JSON line is a row, mapped by the
// table's own definition through go-sql, and a line that does not fit is a
// refusal naming the file and the line. Two files of one name are refused.
func loadFiles(ctx context.Context, db *sql.DB, tables []ddl.Table, tableFiles map[string]string, files []model.StoreFile) error {
	byName, err := filesByName(tables, tableFiles, files)
	if err != nil {
		return err
	}
	handed := make(map[string]model.StoreFile, len(files))
	for _, f := range files {
		handed[f.Name] = f
	}
	return loadTwice(ctx, tableData{db, tables, tableFiles, byName, handed}, load.Bulk, load.Lines)
}

// tableData is what one load writes: the tables of db, and the bytes of the files
// that are theirs.
type tableData struct {
	db     *sql.DB
	tables []ddl.Table
	names  map[string]string
	byName map[string][]byte
	handed map[string]model.StoreFile
}

// loadTwice loads the files with fast, which may send many rows a statement
// and so need not say which line was refused. A refused row rolls that load
// back, and every file is loaded again with exact, from the same bytes: what
// exact answers is the result, also when it takes what fast refused. Any other
// failure, a cancel or the engine's own, comes back at once.
func loadTwice(ctx context.Context, in tableData, fast, exact loader) error {
	refused, err := loadAll(ctx, in, fast)
	if !refused {
		return err
	}
	_, err = loadAll(ctx, in, exact)
	return err
}

// loadAll is one load of every file with lines, in one transaction, and whether
// it failed on a refused row and left nothing behind.
func loadAll(ctx context.Context, in tableData, lines loader) (refused bool, err error) {
	tx, err := in.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: the files: %w", err)
	}
	defer func() {
		if err != nil {
			back := tx.Rollback()
			refused = refused && back == nil
			err = errors.Join(err, back)
		}
	}()
	for _, t := range in.tables {
		name, ok := in.names[t.Name]
		if !ok {
			continue
		}
		data, ok := in.byName[name]
		if !ok {
			continue
		}
		if _, err := lines(ctx, tx, ddl.DuckDB, t, data); err != nil {
			refused = refusesTheRulebook(err, data)
			said := sayable(err)
			at := saidAt(in.handed[name], name, said, err)
			err = said
			if refused {
				err = fmt.Errorf("%w: %w", port.ErrRulebookRefused, err)
			}
			return refused, fmt.Errorf("store: the file %q: %w", at, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("store: the files: %w", err)
	}
	return false, nil
}

// saidAt is the file a refused line of f is said in, name where f is not joined:
// for a joined one the file the line came from, whose number said then gives.
func saidAt(f model.StoreFile, name string, said, err error) string {
	line, ok := errors.AsType[*jsonl.LineError](err)
	u, unsaid := errors.AsType[*unsaidError](said)
	if !ok || !unsaid || len(f.From) == 0 {
		return name
	}
	at, n := f.Place(line.Line)
	u.where = fmt.Sprintf("line %d", n)
	return at
}

// verify runs every check after the load, the dangling-key queries of the
// tables among them: DuckDB is given no key, so the caller hands each one over
// as a check. Every check that finds a row is named in the one refusal, with
// its first rows. A query that fails is no refusal.
func verify(ctx context.Context, db *sql.DB, checks []port.TableCheck) error {
	var broken []model.BrokenCheck
	for _, c := range checks {
		found, err := brokenBy(ctx, db, c)
		if err != nil {
			return fmt.Errorf("store: the check %q: %w", c.Name, err)
		}
		if len(found.Rows) > 0 {
			broken = append(broken, found)
		}
	}
	if len(broken) > 0 {
		return fmt.Errorf("%w: %w", ErrBroken, &model.BrokenChecks{Checks: broken})
	}
	return nil
}

// The bounds of what a refusal holds of one check: its rows, and the bytes of a
// value printed whole.
const (
	maxBrokenRows  = 20
	maxBrokenValue = 200
)

// brokenBy is what the check c finds: its first rows, and the count of the
// rest, which are counted as they are read and not kept.
func brokenBy(ctx context.Context, db *sql.DB, c port.TableCheck) (found model.BrokenCheck, err error) {
	found.Check = c.Name
	rows, err := db.QueryContext(ctx, c.Query)
	if err != nil {
		return found, fmt.Errorf("store: query: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil {
		return found, fmt.Errorf("store: columns: %w", err)
	}
	values, into := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		into[i] = &values[i]
	}
	for rows.Next() {
		if len(found.Rows) == maxBrokenRows {
			found.More++
			continue
		}
		if err := rows.Scan(into...); err != nil {
			return found, fmt.Errorf("store: scan: %w", err)
		}
		row := make([]string, len(values))
		for i, v := range values {
			row[i] = printed(v)
		}
		found.Rows = append(found.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return found, fmt.Errorf("store: rows: %w", err)
	}
	return found, nil
}

// printed is a row's value as a refusal holds it: quoted, so what a file holds
// cannot start a line, and whole, since the names mask reads the finished text
// and would miss a name cut in two. A value too long to print is said by its
// length.
func printed(v any) string {
	if v == nil {
		return "NULL"
	}
	s := fmt.Sprint(v)
	if len(s) > maxBrokenValue {
		return fmt.Sprintf("a value of %d bytes", len(s))
	}
	return strconv.Quote(s)
}

// viewName is what a definition may be called: a lower-case word of letters,
// digits and underscores, so a name from the caller is never SQL text.
var viewName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// define makes each definition a view over the tables, after them, and refuses
// a name that is no word or a query that is not one SELECT, as go-sql's
// query.OneSelect judges it: the check Runner.Run makes, on the handle that
// writes, where the read-only runner cannot make the view.
func define(ctx context.Context, db *sql.DB, definitions []port.Definition) error {
	for _, d := range definitions {
		if !viewName.MatchString(d.Name) {
			return fmt.Errorf("store: the definition %q is not a lower-case word: %w", d.Name, port.ErrRulebookRefused)
		}
		if err := query.OneSelect(ctx, d.Query); errors.Is(err, query.ErrNotOneSelect) {
			return fmt.Errorf("store: the definition %q is not one SELECT: %w: %w", d.Name, port.ErrRulebookRefused, err)
		} else if err != nil {
			return fmt.Errorf("store: the definition %q: %w", d.Name, err)
		}
		statements, err := ddl.RenderViews(ddl.DuckDB, []ddl.View{{Name: d.Name, Query: d.Query}})
		if err != nil {
			return fmt.Errorf("store: the definition %q: %w: %w", d.Name, port.ErrRulebookRefused, err)
		}
		for _, statement := range statements {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("store: the definition %q: %w: %w", d.Name, port.ErrRulebookRefused, err)
			}
		}
	}
	return nil
}
