package coreapi

// The example pairs a review file shows (S17).

import (
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// pairsFunc reads the example pair n of a rule, nil where there is none to show.
type pairsFunc = func(model.RuleID, int) (*model.RulePair, error)

// lockPairs reads the pairs of the release l was loaded at, from the copy the
// project was read at.
// book is the followed book as shown: of a private rule no pair is read.
func lockPairs(p port.Ports, l project.Loaded, book model.Book) pairsFunc {
	all := &projectRead{p: p, l: l}
	of := func(r *projectRead) pairsFunc {
		return reviewPairs(p, pairPlace{root: r.l.Rulebook, names: port.AnyName}, r.pairFiles)
	}
	if !textsHeld(l, book) {
		return func(id model.RuleID, n int) (*model.RulePair, error) {
			// a later rulebook's rule is in that rulebook's release
			r, local := all.releaseWriting(id)
			return of(r)(local, n)
		}
	}
	private := map[string]bool{book.Identity.Name: book.Identity.Private}
	for _, other := range book.Others {
		private[other.Name] = other.Private
	}
	entries := l.Pin.Entries()
	names, cut := make([]string, len(entries)), make([]bool, len(entries))
	for i, e := range entries {
		names[i], cut[i] = e.Rulebook, private[e.Rulebook]
	}
	return joinPairs(book.Rules, names, cut, func(i int) pairsFunc {
		r := *all
		r.l = l.Of(i)
		return of(&r)
	})
}

// joinPairs are the pairs of a join of the rulebooks names, of gives each one's
// own. Of a held rule there is none, and no cut rulebook is read: a rule shared
// with one has the pair of the first that holds it and is not.
func joinPairs(rules []model.Rule, names []string, cut []bool, of func(int) pairsFunc) pairsFunc {
	held, holders := map[model.RuleID]bool{}, map[model.RuleID][]string{}
	for _, r := range rules {
		holders[r.ID] = r.Books
		if r.Held {
			held[r.ID] = true
		}
	}
	first := slices.Index(cut, false)
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		if held[id] {
			return nil, nil
		}
		i, local := pairHolder(id, holders[id], names, cut, first)
		if i < 0 {
			return nil, nil
		}
		return of(i)(local, n)
	}
}

// pairHolder is the rulebook of a join that the pair of id is read from, -1 for
// none, and the rule's id there. books are those that hold the rule; where the
// join names none, a later rulebook's id says which, and first is the rest's.
func pairHolder(id model.RuleID, books, names []string, cut []bool, first int) (int, model.RuleID) {
	book, local, later := id.Booked()
	if len(books) > 0 {
		at := slices.IndexFunc(books, func(name string) bool {
			i := slices.Index(names, name)
			return i >= 0 && !cut[i]
		})
		if at < 0 {
			return -1, local
		}
		return slices.Index(names, books[at]), local
	}
	if later {
		if i := slices.Index(names, book); i > 0 {
			if cut[i] {
				return -1, local
			}
			return i, local
		}
	}
	return first, id
}

// releasePairs reads the pairs of the release got, which an upgrade moves to. A
// join holds no pair, so each is read from the release of the rulebook its
// rule's id names.
func releasePairs(p port.Ports, got pinnedRelease) pairsFunc {
	if got.entries != nil {
		names, cut := make([]string, len(got.entries)), make([]bool, len(got.entries))
		for i, e := range got.entries {
			names[i], cut[i] = e.pin.rulebook, !e.pin.marked && e.book().Identity.Private
		}
		return joinPairs(got.book().Rules, names, cut, func(i int) pairsFunc { return releasePairs(p, got.entries[i]) })
	}
	return reviewPairs(p, pairPlace{root: got.held.Root, names: port.AnyName}, func(id model.RuleID) ([]model.LockFile, error) {
		var out []model.LockFile
		for _, f := range got.held.List.Files {
			if of, _, _, ok := proof.PairFile(f.Path); ok && of == id {
				out = append(out, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
			}
		}
		return out, nil
	})
}

// errPairNotListed is a file of a copy whose bytes are not those listed.
var errPairNotListed = errors.New("not the file the release lists")

// listedRead is a Tree that reads a listed file only as it was listed.
type listedRead struct {
	port.Tree
	digests map[string]string
}

func (t listedRead) ReadWithin(root model.Root, name string, max int64, names port.Names) ([]byte, error) {
	data, err := t.Tree.ReadWithin(root, name, max, names)
	if want := t.digests[name]; err == nil && want != "" && digest.Prefixed(data) != want {
		return nil, errPairNotListed
	}
	return data, err
}

// reviewPairs reads pair n of a rule among the files of it, at the place at. A
// pair the release does not hold whole is none. A read that failed here is an
// error, since the next one may not fail, and so is a file whose bytes are not
// those listed, a fault of this copy.
func reviewPairs(p port.Ports, at pairPlace, filesOf func(model.RuleID) ([]model.LockFile, error)) pairsFunc {
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		files, err := filesOf(id)
		if err != nil {
			return nil, err
		}
		digests := map[string]string{}
		for _, f := range files {
			digests[path.Join(at.dir, f.Path)] = f.Digest
		}
		read := &failedRead{Tree: listedRead{Tree: p.Tree, digests: digests}}
		r := &projectRead{p: p}
		r.p.Tree = read
		pair := model.RulePair{Number: n}
		var why string
		if pair.Good, why = r.example(at, files, n, "good"); why == "" {
			pair.Bad, why = r.example(at, files, n, "bad")
		}
		switch {
		case errors.Is(read.err, errPairNotListed):
			return nil, fmt.Errorf("pair %d: %s is %w", n, read.path, read.err)
		case read.err != nil && !errors.Is(read.err, pluginbundle.ErrOverBound):
			return nil, fmt.Errorf("pair %d: %s could not be read", n, read.path)
		case why != "":
			return nil, nil
		}
		return &pair, nil
	}
}
