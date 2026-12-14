package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/go-sql/query"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The limits of each query a rulebook answers: the most rows an answer holds,
// the longest a query runs with its rows read, and DuckDB's memory and
// threads. A rulebook's questions are small, so a query past one is refused,
// never cut short.
const (
	maxRows    = 100_000
	maxTime    = 10 * time.Second
	maxMemory  = 512 << 20
	maxThreads = 2
)

// writeSettings open the handle that writes with no access to the files of the
// host either: the definitions and the checks run on it, and a view's FROM is
// bound when the view is made. The load inserts bound values and needs none.
const writeSettings = "?enable_external_access=false"

// New is the adapter of port.Store: each Load makes a store of its own. files
// is the file each table is read from, by table name, as the contract declares
// them; the adapter holds no name of the product, so the caller hands the map
// over. A table with no entry reads no file.
func New(files map[string]string) port.Store {
	return newStore(files, query.Limits{Rows: maxRows, Timeout: maxTime, Memory: maxMemory, Threads: maxThreads})
}

// newStore is the adapter with the limits l, so a test can pass each limit
// with a small query.
func newStore(files map[string]string, l query.Limits) port.Store {
	return adapter{files: maps.Clone(files), limits: l}
}

type adapter struct {
	files  map[string]string
	limits query.Limits
}

// Load makes the tables in a database file inside a private folder, loads the
// files into them, makes the definitions as views, runs the checks (the keys
// among them), and closes the handle that wrote. go-sql's guarded runner then
// opens the file read only and locked down, and answers every Select. The
// tables and the files load in a transaction each, and the definitions and
// the checks run outside any: the whole is atomic because no other handle
// sees the file and a Load that fails removes the folder, leaving nothing
// behind. Nothing it holds is shared with another Load.
func (a adapter) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (rb port.Rulebook, err error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("store: load: no tables: %w", port.ErrRulebookRefused)
	}
	dir, remove, err := trust.FreshFolder(nil, "store-")
	if err != nil {
		return nil, fmt.Errorf("store: load: the private folder: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, remove())
		}
	}()
	file := filepath.Join(dir, "rulebook.duckdb")
	if err := a.write(ctx, file, tables, checks, definitions, files); err != nil {
		return nil, err
	}
	run, err := query.Open(ctx, file, a.limits)
	if err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	return &rulebook{run: run, dir: dir, remove: remove}, nil
}

// write is the one handle that writes: it makes the tables, loads the files,
// verifies, and is closed before the store is read.
func (a adapter) write(ctx context.Context, file string, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (err error) {
	db, err := open(ctx, file+writeSettings)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := apply(ctx, db, tables); err != nil {
		return err
	}
	if err := loadFiles(ctx, db, tables, a.files, files); err != nil {
		return err
	}
	if err := define(ctx, db, definitions); err != nil {
		return err
	}
	return verify(ctx, db, checks)
}

// rulebook is one loaded store, answered by go-sql's guarded runner. A Select
// holds the read lock and Close the write lock, so no query runs on a closed
// database.
type rulebook struct {
	mu     sync.RWMutex
	run    *query.Runner
	dir    string
	remove func() error
	closed bool
}

// Select answers q, which go-sql's runner takes only as one SELECT, with
// params as its bound values, and answers its rows. What is not one SELECT
// matches port.ErrNotSelect and runs nothing, and so does a query the engine
// refuses (refusedByEngine). A query past the limits is refused whole: its
// error matches query.ErrTooManyRows or context.DeadlineExceeded.
func (r *rulebook) Select(ctx context.Context, q string, params ...any) (model.StoreRows, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", port.ErrClosed)
	}
	a, err := r.run.Run(ctx, q, params...)
	if errors.Is(err, query.ErrNotOneSelect) || refusedByEngine(err) {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", errors.Join(port.ErrNotSelect, err))
	}
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", err)
	}
	return answer(a), nil
}

// refusedByEngine is whether err is DuckDB's refusal of a SELECT that reaches
// past the database, a file or the network, which the lockdown refuses as a
// permission error, read from the error's type and never its text. A write
// inside a WITH, which go-sql's check takes for one SELECT, is refused by the
// read-only database as an invalid input; DuckDB gives that refusal no
// narrower type, so it is not mapped, and its error stays the database's
// until go-sql's check refuses it.
func refusedByEngine(err error) bool {
	var de *duckdb.Error
	return errors.As(err, &de) && de.Type == duckdb.ErrorTypePermission
}

// Close releases the database and removes the private folder. A second Close
// does nothing.
func (r *rulebook) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return errors.Join(r.run.Close(), r.remove())
}

// answer is a, with the cells the port names.
func answer(a query.Answer) model.StoreRows {
	out := model.StoreRows{Columns: a.Columns, Rows: make([][]any, 0, len(a.Rows))}
	for _, row := range a.Rows {
		cells := make([]any, len(row))
		for i, c := range row {
			cells[i] = cell(c)
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// cell is v as nil, a string, an int64, a float64 or a bool: the driver's own
// types never cross the port.
func cell(v any) any {
	switch x := v.(type) {
	case nil, string, int64, float64, bool:
		return x
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case float32:
		return float64(x)
	case []byte:
		return string(x)
	case interface{ Float64() float64 }: // the driver's decimal
		return x.Float64()
	default:
		return fmt.Sprint(x)
	}
}

// refused are the words that make a statement more than one plain read, wherever
// they stand outside a quoted text: a write, a setting, an attach, a pragma, and
// the functions that read a file of the host.
func isRefused(w string) bool {
	switch w {
	case "insert", "update", "delete", "drop", "create", "alter",
		"attach", "detach", "copy", "pragma", "call", "set",
		"install", "load", "export", "import", "truncate", "merge",
		"vacuum", "checkpoint", "use",
		"read_csv", "read_csv_auto", "read_json", "read_json_auto",
		"read_ndjson", "read_parquet", "read_text", "read_blob", "glob":
		return true
	}
	return false
}

// oneSelect is whether q is one SELECT or WITH statement: it starts with one of
// the two, holds no semicolon but a last one, and names no refused word outside
// a quoted text. It guards the definitions alone: they are made as views on
// the handle that writes, where go-sql's runner, read only, cannot run. Select
// goes through the runner.
func oneSelect(q string) bool {
	low := strings.ToLower(strings.TrimSpace(q))
	low = strings.TrimSpace(strings.TrimSuffix(low, ";"))
	if !strings.HasPrefix(low, "select ") && !strings.HasPrefix(low, "with ") {
		return false
	}
	var quote rune
	var word strings.Builder
	ok := func() bool {
		w := word.String()
		word.Reset()
		return !isRefused(w)
	}
	for _, c := range low {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			if !ok() {
				return false
			}
			quote = c
		case c == ';':
			return false
		case c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			word.WriteRune(c)
		default:
			if !ok() {
				return false
			}
		}
	}
	return quote == 0 && ok()
}
