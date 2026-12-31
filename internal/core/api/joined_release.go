package coreapi

// The releases of a pin's entries as one: the book of each joined under one id
// form (link.Join), the files they place and run (release.Join), and the checks
// each lists. What is one rulebook's own, its lock, its publishers, its
// installed package and its rule maps, is read from its entry.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// joinedRelease is entries, the releases of the pin's entries in its order,
// under the names, as one release. What two of them hold and do not agree on
// is refused, naming both.
func joinedRelease(tree port.Tree, names []string, entries []pinnedRelease) (pinnedRelease, error) {
	books := make([]link.NamedBook, len(entries))
	parts := make([]release.Part, len(entries))
	for i, e := range entries {
		books[i] = link.NamedBook{Name: names[i], Book: e.book}
		parts[i] = release.Part{Rulebook: names[i], Got: e.held}
	}
	book, ids, err := link.JoinNamed(books)
	if err != nil {
		return pinnedRelease{}, fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	held, err := release.Join(parts, func(root model.Root, at string) ([]byte, error) {
		return tree.ReadWithin(root, at, release.MaxFile, port.AnyName)
	})
	if err != nil {
		return pinnedRelease{}, fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	out := pinnedRelease{book: book, fromTables: true, pin: entries[0].pin, source: entries[0].source, held: held, entries: entries, ids: ids}
	written := joinedIDs(out)
	var from []string // the rulebook each of out.code is first of
	for i, e := range entries {
		for _, c := range e.code {
			at := slices.IndexFunc(out.code, func(was model.ListedChecker) bool { return was.Name == c.Name })
			if at < 0 {
				out.code, from = append(out.code, c), append(from, names[i])
				continue
			}
			// its files are the same (release.Join): who publishes them is
			// asked of each release, and one yes answers for one
			if was := out.code[at].Publisher; was != c.Publisher {
				return pinnedRelease{}, fmt.Errorf("%w: %w", ErrNotReady, &release.Clash{Msg: fmt.Sprintf(
					"the rulebooks %s and %s list the check %s under the publishers %q and %q: a project takes it from one, so they name the same", from[at], names[i], c.Name, was, c.Publisher)})
			}
		}
		for id, releases := range e.trials {
			id = written(i, id)
			if out.trials == nil {
				out.trials = map[model.RuleID][]string{}
			}
			out.trials[id] = appendOnce(out.trials[id], releases)
		}
		if out.moved == nil {
			out.moved = e.moved
		}
		out.fresh = out.fresh || e.fresh
	}
	return out, nil
}

// appendOnce is had with each release of more that it does not hold.
func appendOnce(had, more []string) []string {
	for _, r := range more {
		if !slices.Contains(had, r) {
			had = append(had, r)
		}
	}
	return had
}
