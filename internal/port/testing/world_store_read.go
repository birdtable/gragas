package porttest

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// bookReader turns the files of a loaded rulebook into its rows, by the bytes
// of one of them.
type bookReader func(data []byte, files []model.StoreFile) (map[string]model.StoreRows, bool)

// checkerFile is the table of a rulebook's checks, which no book holds.
const checkerFile = "checkers.jsonl"

// checkerColumns are the columns of the query of that table.
const checkerColumns = "name tool publisher from_rulebook licence digest"

// ReadBooks says how the fake reads a rulebook from a file it is handed: a
// load that holds a file read finds a book in answers that book's rows, and
// the rows of the load's own table of checks, so a test writes a release as
// files and seeds nothing for each. It holds beside what SeedStore says, and
// seeding again keeps it; queries are format.LoadQueries().
func (w *World) ReadBooks(queries map[string]string, read func(data []byte) (model.Book, bool)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.checksQuery = queries["checkers"]
	w.readBooks = func(data []byte, files []model.StoreFile) (map[string]model.StoreRows, bool) {
		book, ok := read(data)
		if !ok {
			return nil, false
		}
		var s StoreSeed
		s.HoldBook("", queries, book)
		rows := s.Books[""]
		if at := slices.IndexFunc(files, func(f model.StoreFile) bool { return f.Name == checkerFile }); at >= 0 {
			rows[queries["checkers"]] = w.checkerRows(files[at].Data)
		}
		return rows, true
	}
}

// checkerRows is the rows of the table of checks data holds, by name.
func (w *World) checkerRows(data []byte) model.StoreRows {
	type row struct{ name, tool, publisher, from, licence, digest string }
	var held []row
	for line := range bytes.Lines(data) {
		v, err := canon.Decode(line)
		r, ok := v.(canon.Object)
		if err != nil || !ok {
			w.t.Errorf("%s holds a line that is no row: %q, %v", checkerFile, line, err)
			continue
		}
		word := func(key string) string {
			if s, ok := r[key].(canon.String); ok {
				return string(s)
			}
			return ""
		}
		held = append(held, row{word("name"), word("tool"), word("publisher"), word("from"), word("licence"), word("digest")})
	}
	slices.SortFunc(held, func(a, b row) int { return cmp.Compare(a.name, b.name) })
	out := model.StoreRows{Columns: strings.Fields(checkerColumns)}
	for _, r := range held {
		out.Rows = append(out.Rows, []any{r.name, r.tool, r.publisher, nullable(r.from), nullable(r.licence), nullable(r.digest)})
	}
	return out
}

// ownChecks fills the table of checks in over from the load's own file of it,
// where the book held for the load holds none: a book names no checks.
func (w *World) ownChecks(over map[string]model.StoreRows, files []model.StoreFile) {
	at := slices.IndexFunc(files, func(f model.StoreFile) bool { return f.Name == checkerFile })
	if at >= 0 && w.checksQuery != "" && len(over[w.checksQuery].Rows) == 0 {
		over[w.checksQuery] = w.checkerRows(files[at].Data)
	}
}

// seedFor is the seed a load of files is answered from: the store's, with the
// rows of the book the files hold over it, or false when there is neither.
func (w *World) seedFor(files []model.StoreFile) (seed StoreSeed, seeded, stated bool) {
	if w.store != nil {
		seed = *w.store
	}
	for _, f := range files {
		rows, held := seed.Books[string(f.Data)]
		if !held && w.readBooks != nil {
			rows, held = w.readBooks(f.Data, files)
		}
		if held {
			over := map[string]model.StoreRows{}
			maps.Copy(over, seed.Selects)
			maps.Copy(over, rows)
			w.ownChecks(over, files)
			seed.Selects = over
			return seed, true, true
		}
	}
	return seed, w.store != nil, false
}
