package porttest

import "github.com/birdtable/gragas/internal/model"

// bookReader turns the bytes of one file of a loaded rulebook into its rows.
type bookReader func(data []byte) (map[string]model.StoreRows, bool)

// ReadBooks says how the fake reads a rulebook from a file it is handed: a
// load that holds a file read finds a book in answers that book's rows, so a
// test writes a release as files and seeds nothing for each. It holds beside
// what SeedStore says, and seeding again keeps it; queries are
// format.LoadQueries().
func (w *World) ReadBooks(queries map[string]string, read func(data []byte) (model.Book, bool)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.readBooks = func(data []byte) (map[string]model.StoreRows, bool) {
		book, ok := read(data)
		if !ok {
			return nil, false
		}
		var s StoreSeed
		s.HoldBook("", queries, book)
		return s.Books[""], true
	}
}

// seedFor is the seed a load of files is answered from: the store's, with the
// rows of the book the files hold over it, or false when there is neither.
func (w *World) seedFor(files []model.StoreFile) (StoreSeed, bool) {
	seed := StoreSeed{}
	if w.store != nil {
		seed = *w.store
	}
	for _, f := range files {
		rows, held := seed.Books[string(f.Data)]
		if !held && w.readBooks != nil {
			rows, held = w.readBooks(f.Data)
		}
		if held {
			over := map[string]model.StoreRows{}
			for q, r := range seed.Selects {
				over[q] = r
			}
			for q, r := range rows {
				over[q] = r
			}
			seed.Selects = over
			return seed, true
		}
	}
	return seed, w.store != nil
}
