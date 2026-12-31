package coreapi

// The rulebook a project's pin names, as a check reads it.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinnedBook reads the rulebook the pin of l names, once no run is left open
// in it (refuseOpenRun). A book that cannot judge the project (bookReady) is
// ErrNotReady: nothing can be said against it. A pinned release's files are
// read as Load walked them (heldTree), and one that is not is refused. A
// release is asked for here once it is known to hold no rulebook.json
// (projectBook), so one that holds the table of an older gragas at its top is
// not loaded: the finder would take that table for a book.
func pinnedBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string) (BookReport, error) {
	if err := refuseOpenRun(ctx, p, l.Rulebook); err != nil {
		return BookReport{}, err
	}
	read, refused := heldRulebook(p, l)
	if l.Pin.Version != "" {
		if e, err := read.Tree.Stat(l.Rulebook, contract.TableFiles()["rulebook"]); err == nil && !e.Dir {
			return BookReport{}, noTable(l, ErrNoBook)
		}
	}
	rep, err := LoadBookNamed(ctx, read, l.Rulebook, namesFile)
	if r := refused(); r != nil {
		return BookReport{}, r
	}
	if errors.Is(err, ErrNoBook) && l.Pin.Version != "" {
		return BookReport{}, noTable(l, err)
	}
	if err != nil {
		// a load says its file below the rulebook, and not which rulebook
		if l.Tried != "" {
			err = fmt.Errorf("%s: %w", l.Tried, err)
		}
		return BookReport{}, err
	}
	if l.Pin.Version != "" {
		releasedParent(rep.Book.Identity.Extends)
	}
	if err := bookReady(rep, l); err != nil {
		return BookReport{}, err
	}
	return rep, nil
}

// noTable is the release l pins with no rulebook in it that this gragas reads,
// err saying what was looked for: not ready, with wayOut's words for the way on.
func noTable(l project.Loaded, err error) error {
	return projectNotReady(&project.NotReady{
		Why:  "release " + l.Pin.Version + " of " + l.Pin.Rulebook + ", which " + l.PinPath + " names, " + release.NoTable,
		Err:  err,
		Next: newerRelease(sourceOf(l.Pin, "", "")),
	})
}

// releasedParent holds the parent a release's book names to what is read of
// it. The book is another party's, and git also takes a path, so a source that
// is no address a release may carry is none, and a name spelled as an address
// with a login in it is said nowhere.
func releasedParent(e *model.Extends) {
	if e == nil {
		return
	}
	if e.Source != "" && !model.PortableSource(e.Source) {
		e.Source, e.SourceRefused = "", true
	}
	if model.SecretFault(e.Rulebook) != "" {
		e.Rulebook = "(its name is not shown)"
	}
}

// bookReady is ErrNotReady when the rulebook the pin names cannot judge the
// project: it has findings or no rule, lacks a part or a kind the pin names,
// or a rule of the pinned parts gives a path that is not a glob it reads
// (globsUnread).
func bookReady(rep BookReport, l project.Loaded) error {
	if len(rep.Findings) > 0 {
		return fmt.Errorf("%w: %s has %d finding(s), the first: %s: %s; run gragas check in it", ErrNotReady, l.BookName(), len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	if len(rep.Book.Rules) == 0 {
		return fmt.Errorf("%w: %s holds no rule", ErrNotReady, l.BookName())
	}
	if lacking := partsLacking(rep.Book, l.Pin.Parts()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the rulebook does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(rep.Book, l.Pin.Kinds()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the rulebook's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if err := pinTagRefusal(rep.Book, l); err != nil {
		return err
	}
	if rule, why := globsUnread(rep.Book, project.DeclaredScope(rep.Book, l.Pin.Tags).Parts); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w; fix it in %s", ErrNotReady, rule, why, holderOf(l, rule))
	}
	return nil
}

// holderOf is where the rule of id is written: the folder of the project's own
// rules for an id under the pin's name, else the rulebook.
func holderOf(l project.Loaded, id string) string {
	if l.Own != "" && strings.HasPrefix(id, l.Pin.Name+".") {
		return ownFolder
	}
	return "the rulebook"
}

// tagsLacking is the pin's tags of other dimensions than part and kind, in its
// order, that the book's vocabulary does not hold.
func tagsLacking(b model.Book, declared []string) []string {
	have := map[string]bool{}
	for _, t := range b.Vocabulary.Tags {
		have[model.TagName(t.Dimension, t.ID)] = true
	}
	return slices.DeleteFunc(slices.Clone(project.ScopeFrom(declared).Tags), func(t string) bool { return have[t] })
}

// pinTagRefusal is why a pin that declares a tag b lacks is not judged, nil for
// one that declares none.
func pinTagRefusal(b model.Book, l project.Loaded) error {
	if lacking := tagsLacking(b, l.Pin.Tags); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the tag %s, which the rulebook does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	return nil
}

// partsLacking is the parts, in the pin's order, that the book's structure
// does not hold.
func partsLacking(b model.Book, parts []string) []string {
	have := map[string]bool{}
	for _, layer := range b.Structure.Layers {
		for _, part := range layer.Parts {
			have[part.Slug] = true
		}
	}
	var out []string
	for _, p := range parts {
		if !have[p] {
			out = append(out, p)
		}
	}
	return out
}
