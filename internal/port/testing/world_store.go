package porttest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StoreSeed is what the rulebook holds, as the fake answers it: the rows each
// query text gets. The fake runs no SQL, so a query it was not seeded for is a
// call the test did not seed.
type StoreSeed struct {
	// Selects is the rows of each query, by its text with white space at both ends trimmed.
	Selects map[string]model.StoreRows
	// Others, when set, answers a query that Selects does not hold.
	Others func(query string) model.StoreRows
	// Refuses, when set, is what Load answers once it has taken the files, as
	// the real store answers a rulebook that breaks a table or a check: an
	// error that matches port.ErrRulebookRefused. Fails is the engine's own failure
	// instead, one that matches nothing of the rulebook.
	Refuses error
	Fails   error
	// Books are the rows of a rulebook or release, each by the exact bytes of
	// one of its files, such as its rulebook.json: a load that holds that file
	// answers these rows before Selects, so two releases differ in one test.
	Books map[string]map[string]model.StoreRows
}

// HoldBook gives s the rows of book for a load that holds a file of exactly
// mark's bytes; queries are format.LoadQueries(). A rule that says no standing
// stands active.
func (s *StoreSeed) HoldBook(mark string, queries map[string]string, book model.Book) {
	book.Rules = slices.Clone(book.Rules)
	for i := range book.Rules {
		if book.Rules[i].Standing == "" {
			book.Rules[i].Standing = "active"
		}
	}
	if s.Books == nil {
		s.Books = map[string]map[string]model.StoreRows{}
	}
	s.Books[mark] = BookRows(queries, book)
}

// StoreLoad is one Load the fake took: the tables, the checks and the files as given.
type StoreLoad struct {
	Tables      []ddl.Table
	Checks      []port.TableCheck
	Definitions []port.Definition
	Files       []model.StoreFile
}

// StoreAsk is one Select the fake took: the query as given and its params.
type StoreAsk struct {
	Query  string
	Params []any
}

// SeedStore says what the rulebook holds, and seeding it again replaces what it
// held.
func (w *World) SeedStore(s StoreSeed) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for what, rows := range seedRows(s) {
		if err := rows.Check(); err != nil {
			w.t.Errorf("SeedStore: %s: %v", what, err)
			return
		}
	}
	w.store = &StoreSeed{Selects: maps.Clone(s.Selects), Others: s.Others, Refuses: s.Refuses, Fails: s.Fails, Books: maps.Clone(s.Books)}
}

// StoreLoaded is every Load the fake took, in order, each with its own copy of
// the bytes.
func (w *World) StoreLoaded() []StoreLoad {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.storeLoaded)
}

// StoreAsked is every Select the fake took, in order.
func (w *World) StoreAsked() []StoreAsk {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.storeAsked)
}

type storePort struct{ w *World }

// Load answers the seeded rulebook, once there are tables; an
// unseeded store is an unseeded call.
func (p storePort) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("Store.Load: %w", err)
	}
	w := p.w
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(tables) == 0 {
		return nil, fmt.Errorf("Store.Load: no tables: %w", port.ErrRulebookRefused)
	}
	for _, d := range definitions {
		if d.Name == "" || !isSelect(d.Query) {
			return nil, fmt.Errorf("Store.Load: definition %q is not a name and one SELECT", d.Name)
		}
	}
	seed, seeded, err := w.tablesOver(tables, files)
	if err != nil {
		return nil, fmt.Errorf("Store.Load: %w", err)
	}
	// A load of no files is of an empty rulebook, which no test has to seed: it
	// answers the standing query alone, from that query's own bound rows.
	if !seeded && (files == nil || len(files) > 0) {
		return nil, w.unseeded("Store.Load", "no store is seeded")
	}
	kept := StoreLoad{Tables: slices.Clone(tables), Checks: slices.Clone(checks), Definitions: slices.Clone(definitions), Files: make([]model.StoreFile, len(files))}
	for i, f := range files {
		kept.Files[i] = model.StoreFile{Name: f.Name, Data: slices.Clone(f.Data)}
	}
	w.storeLoaded = append(w.storeLoaded, kept)
	if seed.Fails != nil {
		return nil, seed.Fails
	}
	if seed.Refuses != nil {
		return nil, fmt.Errorf("%w: %w", port.ErrRulebookRefused, seed.Refuses)
	}
	return &rulebook{w: w, seed: seed}, nil
}

// tablesOver is the seed of files, with the rows of the tables they hold over
// it, and whether there is one. A file the test gave a book for is that book,
// and not read as tables.
func (w *World) tablesOver(tables []ddl.Table, files []model.StoreFile) (StoreSeed, bool, error) {
	seed, seeded, stated := w.seedFor(files)
	if w.loadQueries == nil || stated {
		return seed, seeded, nil
	}
	rows, held, err := tableSeed(w.loadQueries, columnDefaults(tables), files)
	if err != nil || !held {
		return seed, seeded, err
	}
	over := maps.Clone(seed.Selects)
	if over == nil {
		over = map[string]model.StoreRows{}
	}
	maps.Copy(over, rows)
	seed.Selects = over
	return seed, true, nil
}

type rulebook struct {
	w      *World
	seed   StoreSeed
	closed bool
}

// writeWords are the words that make a statement more than a read, in any
// place of it: a WITH that holds an INSERT or a DELETE is not a SELECT.
func writeWords() map[string]bool {
	return map[string]bool{"insert": true, "update": true, "delete": true, "drop": true, "create": true,
		"alter": true, "attach": true, "detach": true, "copy": true, "pragma": true, "call": true, "set": true,
		"install": true, "load": true, "export": true, "import": true, "truncate": true, "replace": true,
		"merge": true, "vacuum": true, "checkpoint": true, "use": true,
		"read_csv": true, "read_csv_auto": true, "read_json": true, "read_json_auto": true,
		"read_ndjson": true, "read_parquet": true, "read_text": true, "read_blob": true, "glob": true}
}

// isSelect is whether q is one SELECT or WITH statement, as far as a fake that
// runs no SQL can tell: it starts with SELECT or WITH, has no semicolon but a
// last one, and names no write word outside a quoted string.
func isSelect(q string) bool {
	q = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(q), ";"))
	low := strings.ToLower(q)
	if !strings.HasPrefix(low, "select ") && !strings.HasPrefix(low, "with ") {
		return false
	}
	inString := false
	banned := writeWords()
	word := strings.Builder{}
	flush := func() bool {
		w := word.String()
		word.Reset()
		return !banned[w]
	}
	for _, c := range low {
		switch {
		case c == '\'':
			inString = !inString
			if !flush() {
				return false
			}
		case inString:
		case c == ';':
			return false
		case c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			word.WriteRune(c)
		default:
			if !flush() {
				return false
			}
		}
	}
	return flush()
}

func (r *rulebook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	if err := ctx.Err(); err != nil {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", err)
	}
	r.w.mu.Lock()
	defer r.w.mu.Unlock()
	if r.closed {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", port.ErrClosed)
	}
	if !isSelect(query) {
		return model.StoreRows{}, fmt.Errorf("Rulebook.Select: %w", port.ErrNotSelect)
	}
	r.w.storeAsked = append(r.w.storeAsked, StoreAsk{Query: query, Params: slices.Clone(params)})
	rows, ok := r.seed.Selects[strings.TrimSpace(query)]
	if !ok {
		rows, ok = standingRows(query, params)
	}
	if !ok && r.seed.Others != nil {
		rows, ok = r.seed.Others(query), true
	}
	if !ok {
		return model.StoreRows{}, r.w.unseeded("Rulebook.Select", "the query %q", query)
	}
	return cloneRows(rows), nil
}

func (r *rulebook) Close() error {
	r.w.mu.Lock()
	defer r.w.mu.Unlock()
	r.closed = true
	return nil
}

// cloneRows is rows with its own slices, so a caller that changes an answer
// changes no seed.
func cloneRows(in model.StoreRows) model.StoreRows {
	out := model.StoreRows{Columns: slices.Clone(in.Columns), Rows: make([][]any, len(in.Rows))}
	for i, row := range in.Rows {
		out.Rows[i] = slices.Clone(row)
	}
	return out
}

// seedRows is every rows a seed holds, each named for a failure.
func seedRows(s StoreSeed) map[string]model.StoreRows {
	out := map[string]model.StoreRows{}
	for q, r := range s.Selects {
		out["the query "+q] = r
	}
	return out
}

// CountLoads is s with every Load that reaches it counted, and the count.
func CountLoads(s port.Store) (port.Store, func() int) {
	c := &countedStore{Store: s}
	return c, func() int { return int(c.loads.Load()) }
}

type countedStore struct {
	port.Store
	loads atomic.Int32
}

func (s *countedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	s.loads.Add(1)
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// KeepLoad is s keeping what the Load handed the most files was handed, and a
// load of the same again, for a caller that reads the store a command made and closed.
func KeepLoad(s port.Store) (port.Store, func(context.Context) (port.Rulebook, error)) {
	k := &keptStore{Store: s}
	return k, func(ctx context.Context) (port.Rulebook, error) { return k.again(ctx) }
}

type keptStore struct {
	port.Store
	most  int
	again func(context.Context) (port.Rulebook, error)
}

func (s *keptStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	if len(files) > s.most {
		s.most = len(files)
		s.again = func(ctx context.Context) (port.Rulebook, error) {
			return s.Store.Load(ctx, tables, checks, definitions, files)
		}
	}
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// Reanswer is s with every answer of a rulebook's Select handed to as with
// its query, to be changed in place before the caller reads it.
func Reanswer(s port.Store, as func(query string, got model.StoreRows)) port.Store {
	return &reansweredStore{Store: s, as: as}
}

type reansweredStore struct {
	port.Store
	as func(string, model.StoreRows)
}

func (s *reansweredStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	rb, err := s.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return &reansweredRulebook{Rulebook: rb, as: s.as}, nil
}

type reansweredRulebook struct {
	port.Rulebook
	as func(string, model.StoreRows)
}

func (r *reansweredRulebook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	got, err := r.Rulebook.Select(ctx, query, params...)
	if err != nil {
		return got, fmt.Errorf("%w", err)
	}
	r.as(query, got)
	return got, nil
}

// AfterLoad is s with then called after every Load, while the rulebook it
// answered is still open.
func AfterLoad(s port.Store, then func()) port.Store { return &watchedStore{Store: s, then: then} }

type watchedStore struct {
	port.Store
	then func()
}

func (s *watchedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	rb, err := s.Store.Load(ctx, tables, checks, definitions, files)
	s.then()
	return rb, err
}

// columnDefaults is the default each column of tables declares, by table and
// column.
func columnDefaults(tables []ddl.Table) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, t := range tables {
		for _, c := range t.Columns {
			if c.Default == nil {
				continue
			}
			if out[t.Name] == nil {
				out[t.Name] = map[string]string{}
			}
			out[t.Name][c.Name] = *c.Default
		}
	}
	return out
}

// EmptyRulebook is a load of no files, which answers the standing query alone.
func EmptyRulebook(ctx context.Context, p port.Ports) (port.Rulebook, error) {
	rb, err := p.Store.Load(ctx, []ddl.Table{{Name: "rules"}}, nil, nil, []model.StoreFile{})
	if err != nil {
		return nil, fmt.Errorf("load an empty rulebook: %w", err)
	}
	return rb, nil
}
