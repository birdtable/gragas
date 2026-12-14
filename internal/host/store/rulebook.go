package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"sync"

	"github.com/birdtable/go-sql/ddl"

	"github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readOnlySettings open the file a load made as a database that nothing can
// write to and that reads no file of the host: a query cannot change a row,
// and a file-reading function or a bare path in a FROM is refused by the engine.
const readOnlySettings = "?access_mode=read_only&enable_external_access=false"

// writeSettings open the handle that writes with no access to the files of the
// host either: the definitions and the checks run on it, and a view's FROM is
// bound when the view is made. The load inserts bound values and needs none.
const writeSettings = "?enable_external_access=false"

// New is the adapter of port.Store: each Load makes a store of its own. files
// is the file each table is read from, by table name, as the contract declares
// them; the adapter holds no name of the product, so the caller hands the map
// over. A table with no entry reads no file.
func New(files map[string]string) port.Store { return adapter{files: maps.Clone(files)} }

type adapter struct {
	files map[string]string
	cache *Cache // nil: no speed copy (WithCache sets it)
}

// Load makes the tables in a database file inside a private folder, loads the
// files into them, makes the definitions as views, runs the checks (the keys
// among them), closes the handle that wrote, and opens the file again for
// reading alone. The tables and the files load in a transaction each, and the
// definitions and the checks run outside any: the whole is atomic because no
// other handle sees the file and a Load that fails removes the folder, leaving
// nothing behind. Nothing it holds is shared with another Load.
func (a adapter) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (rb port.Rulebook, err error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("store: load: no tables: %w", port.ErrRulebookRefused)
	}
	if a.cache != nil {
		if rb, ok, err := a.fromCopy(ctx, tables, checks, definitions, files); err != nil || ok {
			return rb, err
		}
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
	db, err := open(ctx, file+readOnlySettings)
	if err != nil {
		return nil, err
	}
	return &rulebook{db: db, dir: dir, remove: remove}, nil
}

// fromCopy opens the cache's copy of this load for reading alone, built by
// write when it is missing or stale, and true; or false below the threshold.
// The copy is the cache's, so Close leaves it in place.
func (a adapter) fromCopy(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, bool, error) {
	stmts, err := ddl.Render(ddl.DuckDB, tables)
	if err != nil {
		return nil, false, fmt.Errorf("store: the tables: %w", errors.Join(port.ErrRulebookRefused, err))
	}
	key := keyOf(stmts, checks, definitions, a.files, files)
	path, ok, err := a.cache.copyOf(ctx, rowsIn(files), key, func(ctx context.Context, file string) error {
		return a.write(ctx, file, tables, checks, definitions, files)
	})
	if err != nil || !ok {
		return nil, false, err
	}
	db, err := open(ctx, path+readOnlySettings)
	if err != nil {
		return nil, false, err
	}
	return &rulebook{db: db, remove: func() error { return nil }}, true, nil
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

// rulebook is one loaded store. A Select holds the read lock and Close the
// write lock, so no query runs on a closed database.
type rulebook struct {
	mu     sync.RWMutex
	db     *sql.DB
	dir    string
	remove func() error
	closed bool
}

// Select runs one SELECT with params bound and answers its rows.
func (r *rulebook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", port.ErrClosed)
	}
	if !oneSelect(query) {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", port.ErrNotSelect)
	}
	rows, err := r.db.QueryContext(ctx, query, params...)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", err)
	}
	out, err := collect(rows)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", err)
	}
	return out, nil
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
	return errors.Join(r.db.Close(), r.remove())
}

// collect reads every row, with the cells the port names.
func collect(rows *sql.Rows) (out model.StoreRows, err error) {
	defer func() { err = errors.Join(err, rows.Close()) }()
	cols, err := rows.Columns()
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("store: columns: %w", err)
	}
	out = model.StoreRows{Columns: cols, Rows: [][]any{}}
	for rows.Next() {
		cells := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range cells {
			ptrs[i] = &cells[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return model.StoreRows{}, fmt.Errorf("store: scan: %w", err)
		}
		for i, c := range cells {
			cells[i] = cell(c)
		}
		out.Rows = append(out.Rows, cells)
	}
	if err := rows.Err(); err != nil {
		return model.StoreRows{}, fmt.Errorf("store: rows: %w", err)
	}
	return out, nil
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
// a quoted text. It stands until go-sql's guarded runner takes its place.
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
