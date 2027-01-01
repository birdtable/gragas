package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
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
// the most bytes it holds as go-sql counts them, the longest a query runs with
// its rows read, and DuckDB's memory and threads. A rulebook's questions are small, so a query past one is refused,
// never cut short.
//
// maxOpenTime is the longest the opening of the store's file may take. The
// person did not ask for it and can't make it smaller, so its time is there
// only to end a hang. The driver opens the file in a call that looks at no
// context, so an opening held there ends only when the driver does.
const (
	maxRows     = 100_000
	maxBytes    = 64 << 20
	maxTime     = 10 * time.Second
	maxOpenTime = 60 * time.Second
	maxMemory   = 512 << 20
	maxThreads  = 2
)

// writeSettings open the handle that writes with no access to the files of the
// host either: the definitions and the checks run on it, and a view's FROM is
// bound when the view is made. The load inserts bound values and needs none.
const writeSettings = "?enable_external_access=false"

// privateName is the database file's name in a Load's private folder, a fresh
// load's and a copy's alike.
const privateName = "rulebook.duckdb"

// New is the adapter of port.Store: each Load makes a store of its own. files
// is the file each table is read from, by table name, as the contract declares
// them; the adapter holds no name of the product, so the caller hands the map
// over. A table with no entry reads no file: its rows are derived, by fill, the
// statements every Load runs in order once the files are in, before the
// definitions and the checks; its DROP TABLE statements run after the checks,
// which may read the table that goes. mounts are config.Config's Mounts: a Load's
// private folder may lie on a disk they name, as every other folder gragas
// makes may.
func New(files map[string]string, mounts []string, fill ...string) port.Store {
	return newStore(files, mounts, limits(), fill...)
}

// limits are the limits of each query a rulebook answers and of the opening of
// its file, the speed copy's as well as a fresh load's.
func limits() query.Limits {
	return query.Limits{Rows: maxRows, Bytes: maxBytes, Timeout: maxTime, OpenTimeout: maxOpenTime, Memory: maxMemory, Threads: maxThreads}
}

// newStore is the adapter with the limits l, so a test can pass each limit
// with a small query.
func newStore(files map[string]string, mounts []string, l query.Limits, fill ...string) port.Store {
	return adapter{files: maps.Clone(files), mounts: slices.Clone(mounts), fill: slices.Clone(fill), limits: l}
}

type adapter struct {
	files  map[string]string
	mounts []string
	fill   []string
	limits query.Limits
	cache  *Cache // nil: no speed copy (WithCache sets it)
}

// Load makes the tables in a database file inside a private folder, loads the
// files into them, fills the derived tables, makes the definitions as views,
// runs the checks (the keys among them), drops the tables fill names for it,
// and closes the handle that wrote.
// go-sql's guarded runner then opens the file read only and locked down, and
// answers every Select. The tables, the files and the derived rows take a
// transaction each, and the definitions and the checks run outside any: the
// whole is atomic because no other handle
// sees the file and a Load that fails removes the folder, leaving nothing
// behind. Nothing it holds is shared with another Load.
func (a adapter) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("store: load: no tables: %w", port.ErrRulebookRefused)
	}
	fresh := func(ctx context.Context, keep func(dir string)) (port.Rulebook, error) {
		return a.fresh(ctx, tables, checks, definitions, files, keep)
	}
	program := versions()
	if a.cache == nil || program == "" || rowsIn(files) < a.cache.Threshold(ctx, files) {
		return fresh(ctx, nil)
	}
	stmts, err := ddl.Render(ddl.DuckDB, tables)
	if err != nil {
		return nil, fmt.Errorf("store: the tables: %w: %w", port.ErrRulebookRefused, err)
	}
	return a.cache.load(ctx, written{program, stmts, a.fill, checks, definitions, a.files, files}.key(), a.limits, fresh)
}

// fresh is a Load from the files. keep, when not nil, is called with the
// private folder once the handle that wrote is closed, before the file is
// opened for reading.
func (a adapter) fresh(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile, keep func(dir string)) (rb port.Rulebook, err error) {
	dir, remove, err := trust.FreshFolder(nil, a.mounts, "store-")
	if err != nil {
		return nil, fmt.Errorf("store: load: the private folder: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, remove())
		}
	}()
	if err := openable(dir); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, privateName)
	if err := a.write(ctx, file, tables, checks, definitions, files); err != nil {
		return nil, err
	}
	if keep != nil {
		keep(dir)
	}
	run, err := query.Open(ctx, file, a.limits)
	if err != nil {
		return nil, fmt.Errorf("store: load: %w", opening(ctx, err, a.limits.OpenTimeout))
	}
	return &rulebook{run: run, limit: a.limits.Timeout, dir: dir, remove: remove}, nil
}

// tooLate is the opening of the store's file that outlived its time, in
// gragas's words. It matches context.DeadlineExceeded, by its cause.
type tooLate struct {
	limit time.Duration
	cause error
}

func (e *tooLate) Error() string {
	return fmt.Sprintf("gragas could not open its store in the time that may take (%s); the machine may be very busy, so run the command again", e.limit)
}

func (e *tooLate) Unwrap() error { return e.cause }

// opening is err, which the opening of the store's file under ctx answered
// with limit as its time. An opening that ctx, its caller's, ended is as it
// was: the time was not the store's.
func opening(ctx context.Context, err error, limit time.Duration) error {
	if ctx.Err() == nil && limit > 0 && errors.Is(err, context.DeadlineExceeded) {
		return &tooLate{limit: limit, cause: err}
	}
	return err
}

// write is the one handle that writes: it makes the tables, loads the files,
// fills the tables derived from them, verifies, drops, and is closed before the
// store is read.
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
	derive, drop := dropsLast(a.fill)
	if err := runAll(ctx, db, "the derived tables", derive); err != nil {
		return err
	}
	if err := define(ctx, db, definitions); err != nil {
		return err
	}
	if err := verify(ctx, db, checks); err != nil {
		return err
	}
	return runAll(ctx, db, "the tables to drop", drop)
}

// dropsLast parts fill into what runs before the checks and the DROP TABLE
// statements, which run after them.
func dropsLast(fill []string) (derive, drop []string) {
	for _, s := range fill {
		if strings.HasPrefix(s, "DROP TABLE ") {
			drop = append(drop, s)
		} else {
			derive = append(derive, s)
		}
	}
	return derive, drop
}

// rulebook is one loaded store, answered by go-sql's guarded runner. A Select
// holds the read lock and Close the write lock, so no query runs on a closed
// database.
type rulebook struct {
	mu     sync.RWMutex
	run    *query.Runner
	limit  time.Duration // the longest run lets a query take
	dir    string
	remove func() error
	closed bool
}

// Select answers q, which go-sql's runner takes only as one SELECT, with
// params as its bound values, and answers its rows. What is not one SELECT
// matches port.ErrNotSelect and runs nothing, and so does a query the engine
// refuses (refusedByEngine). A query past the limits is refused whole: its
// error matches query.ErrTooManyRows (maxRows), query.ErrTooManyBytes
// (maxBytes) or context.DeadlineExceeded (maxTime), or is DuckDB's
// out-of-memory error (maxMemory), a *duckdb.Error of ErrorTypeOutOfMemory.
// A query ctx ended matches ctx's error and is no model.QueryStopped: the
// time was its caller's, not the query's.
// A query that would spill past the memory limit reaches for a file, which
// the lockdown refuses, so its error matches port.ErrNotSelect, as above, and
// port.ErrReachesFile, as does that of a query that reads a file.
func (r *rulebook) Select(ctx context.Context, q string, params ...any) (model.StoreRows, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", port.ErrClosed)
	}
	a, err := r.run.Run(ctx, q, bound(params)...)
	if refusedByEngine(err) {
		return model.StoreRows{}, fmt.Errorf("store: select: %w: %w: %w", port.ErrNotSelect, port.ErrReachesFile, err)
	}
	if errors.Is(err, query.ErrNotOneSelect) {
		return model.StoreRows{}, fmt.Errorf("store: select: %w: %w", port.ErrNotSelect, err)
	}
	if err != nil && ctx.Err() != nil {
		return model.StoreRows{}, fmt.Errorf("store: select: %w: %w", ctx.Err(), err)
	}
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("store: select: %w", stopped(err, r.limit))
	}
	return answer(a), nil
}

// stopped is err as model.QueryStopped, for a limit, limit being the time a
// query may take, or DuckDB's own refusal,
// whose words are its message without the excerpt that points into the query,
// except for want of memory, which is said in gragas's words: DuckDB advises a
// setting no query may change. Any other error is as it was.
func stopped(err error, limit time.Duration) error {
	var de *duckdb.Error
	switch {
	// The interrupt that ends a query at its time is a DuckDB error too, so
	// this case is before DuckDB's.
	case errors.Is(err, context.DeadlineExceeded):
		return &model.QueryStopped{Why: fmt.Sprintf("the query ran longer than a query may (%s); ask for less", limit), Err: err}
	case errors.Is(err, query.ErrTooManyRows):
		return &model.QueryStopped{Why: "the answer has more rows than a query may give", Err: err}
	case errors.Is(err, query.ErrTooManyBytes):
		return &model.QueryStopped{Why: "the answer is larger than a query may give", Err: err}
	case errors.As(err, &de) && de.Type == duckdb.ErrorTypeOutOfMemory:
		return &model.QueryStopped{Why: "the query needs more memory than a query may take; ask for fewer rows or columns", Err: err}
	case errors.As(err, &de):
		said, _, _ := strings.Cut(de.Msg, "\n\nLINE ")
		return &model.QueryStopped{Why: strings.Join(strings.Fields(said), " "), Err: err}
	}
	return err
}

// bound is params as the driver takes them: a port.Named is bound to the
// placeholder of its name, and every other value to one by its place.
func bound(params []any) []any {
	out := make([]any, len(params))
	for i, p := range params {
		out[i] = p
		if n, ok := p.(port.Named); ok {
			out[i] = sql.Named(n.Name, n.Value)
		}
	}
	return out
}

// refusedByEngine is whether err is DuckDB's refusal of a SELECT that reaches
// past the database, a file or the network, which the lockdown refuses as a
// permission error, read from the error's type and never its text.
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

// Once is s with the last two rulebooks it loaded kept, so that the steps of a
// command that read one rulebook load it once, also when they read another in
// between, as check reads a change and its base. What is asked for is the same
// when every name is: of the tables, the checks and the definitions, and of
// the files with their bytes and the files they are joined from. A changed byte is another load. A rulebook kept
// is closed when a third load takes its place and no caller holds it, and the
// two left by the store's Close: without it their folders stay on disk.
func Once(s port.Store) *OnceStore {
	return &OnceStore{inner: s}
}

// onceKeeps is how many loads a OnceStore keeps.
const onceKeeps = 2

// OnceStore is the store Once answers. Its Close is the caller's, when the
// process is done with the store.
type OnceStore struct {
	inner port.Store
	mu    sync.Mutex
	// loads is what is kept, the one asked for last at the end.
	loads []*kept
}

// kept is one answer of the store: a rulebook and the handles on it, or the
// rulebook's refusal.
type kept struct {
	asked   asked
	rb      port.Rulebook
	refusal error
	held    int
	evicted bool
}

// Load answers a handle on a rulebook kept when it was asked for before, and
// else loads it from the store beneath, letting go of the oldest first, so
// that no third is built beside two.
func (l *OnceStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("Store.Load: %w", err)
	}
	now := askedOf(tables, checks, definitions, files)
	l.mu.Lock()
	defer l.mu.Unlock()
	var found *kept
	if i := slices.IndexFunc(l.loads, func(k *kept) bool { return k.asked.same(now) }); i >= 0 {
		found = l.loads[i]
		l.loads = append(slices.Delete(l.loads, i, i+1), found)
	} else {
		if err := l.evict(); err != nil {
			return nil, err
		}
		rb, err := l.inner.Load(ctx, tables, checks, definitions, files)
		if err != nil && !errors.Is(err, port.ErrRulebookRefused) {
			return nil, err
		}
		found = &kept{asked: now, rb: rb, refusal: err}
		l.loads = append(l.loads, found)
	}
	if found.refusal != nil {
		return nil, found.refusal
	}
	found.held++
	return &handle{of: l, kept: found}, nil
}

// Close closes the rulebooks kept, whatever handles are on them, since the
// process is done with the store: a handle closed afterwards closes its own
// again, which does nothing. A second Close does nothing either.
func (l *OnceStore) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var errs []error
	for _, k := range l.loads {
		if k.rb != nil {
			errs = append(errs, k.rb.Close())
		}
	}
	l.loads = nil
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("Store.Close: %w", err)
	}
	return nil
}

// evict makes room for one more load, letting go of the oldest when
// onceKeeps are kept; the caller holds mu.
func (l *OnceStore) evict() error {
	if len(l.loads) < onceKeeps {
		return nil
	}
	old := l.loads[0]
	l.loads = slices.Delete(l.loads, 0, 1)
	if old.rb == nil {
		return nil
	}
	old.evicted = true
	if old.held > 0 {
		return nil
	}
	return old.rb.Close()
}

// handle is one caller's hold on a kept rulebook.
type handle struct {
	of     *OnceStore
	kept   *kept
	closed bool
}

func (h *handle) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	h.of.mu.Lock()
	closed := h.closed
	h.of.mu.Unlock()
	if closed {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", port.ErrClosed)
	}
	return h.kept.rb.Select(ctx, query, params...)
}

func (h *handle) Close() error {
	h.of.mu.Lock()
	defer h.of.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true
	h.kept.held--
	if h.kept.evicted && h.kept.held == 0 {
		return h.kept.rb.Close()
	}
	return nil
}

// asked is what a Load was asked for, held in its own bytes.
type asked struct {
	tables      []string
	checks      []port.TableCheck
	definitions []port.Definition
	files       []model.StoreFile
}

func askedOf(tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) asked {
	a := asked{checks: slices.Clone(checks), definitions: slices.Clone(definitions), files: make([]model.StoreFile, len(files))}
	for _, t := range tables {
		a.tables = append(a.tables, t.Name)
	}
	for i, f := range files {
		a.files[i] = model.StoreFile{Name: f.Name, Data: bytes.Clone(f.Data), From: slices.Clone(f.From)}
	}
	slices.SortFunc(a.files, func(x, y model.StoreFile) int { return strings.Compare(x.Name, y.Name) })
	return a
}

func (a asked) same(b asked) bool {
	return slices.Equal(a.tables, b.tables) && slices.Equal(a.checks, b.checks) && slices.Equal(a.definitions, b.definitions) &&
		slices.EqualFunc(a.files, b.files, func(x, y model.StoreFile) bool {
			return x.Name == y.Name && bytes.Equal(x.Data, y.Data) && slices.Equal(x.From, y.From)
		})
}

// Timed is s with each load timed: loading is told how many files a load takes
// and answers what ends it. Only a timed build asks for it. Close is s's.
func Timed(s port.Store, loading func(files int) func()) port.Store {
	return timedStore{s, loading}
}

type timedStore struct {
	port.Store
	loading func(files int) func()
}

func (t timedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	defer t.loading(len(files))()
	return t.Store.Load(ctx, tables, checks, definitions, files)
}

func (t timedStore) Close() error {
	c, ok := t.Store.(io.Closer)
	if !ok {
		return nil
	}
	if err := c.Close(); err != nil {
		return fmt.Errorf("close the timed store: %w", err)
	}
	return nil
}
