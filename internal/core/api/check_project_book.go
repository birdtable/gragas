package coreapi

// The rulebook a project's pin names, as a check reads it.

import (
	"context"
	"encoding/json"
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
	// a folder rulebook that may be private is quoted to no pin that is not
	// marked: a refused book holds no identity, so its rulebook.json is asked
	unquoted := l.Pin.Version == "" && !l.Pin.Private && !folderSaysPublic(p, l.Rulebook)
	if r := refused(); r != nil {
		return BookReport{}, r
	}
	if errors.Is(err, ErrNoBook) && l.Pin.Version != "" {
		return BookReport{}, noTable(l, err)
	}
	if err != nil && unquoted && !errors.Is(err, ErrNoBook) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return BookReport{}, fmt.Errorf("%w: %s could not be read, and why is %s; run gragas check in it", ErrNotReady, l.BookName(), model.HeldText)
	}
	if err != nil {
		// a load says its file below the rulebook, and not which rulebook
		if l.Tried != "" {
			err = fmt.Errorf("%s: %w", l.Tried, err)
		}
		return BookReport{}, err
	}
	rep.Book.Identity.Private = rep.Book.Identity.Private || rep.Refused && unquoted
	if err := bookReady(rep, l); err != nil {
		return BookReport{}, err
	}
	// a folder never meets readPinned, so its texts are held back here, once
	// it was judged whole
	shown := model.Whole(rep.Book).Shown(l.Pin.Private)
	rep.Book, rep.unchecked, rep.texts = shown.Book, shown.Unchecked, shown.Texts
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

// bookReady is ErrNotReady when the rulebook the pin names cannot judge the
// project: it has findings or no rule, lacks a part or a kind the pin names,
// or a rule of the pinned parts gives a path that is not a glob it reads
// (globsUnread).
func bookReady(rep BookReport, l project.Loaded) error {
	if len(rep.Findings) > 0 {
		// a finding's message may quote the rule it is about
		msg := rep.Findings[0].Msg
		if rep.Book.Identity.Private && !l.Pin.Private {
			msg = model.HeldText
		}
		return fmt.Errorf("%w: %s has %d finding(s), the first: %s: %s; run gragas check in it", ErrNotReady, l.BookName(), len(rep.Findings), rep.Findings[0].Entity, msg)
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
		// why quotes the pattern, a text of the rule
		if rep.Book.Identity.Private && !l.Pin.Private {
			why = errors.New(model.HeldText)
		}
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

// folderSaysPublic is whether the rulebook.json of the folder at root can be
// read and does not say private.
func folderSaysPublic(p port.Ports, root model.Root) bool {
	data, err := p.Tree.ReadWithin(root, release.RulebookTable, contract.MaxDocument, port.AnyName)
	return err == nil && tableSaysPublic(data)
}

// tableSaysPublic is whether table, a rulebook.json, reads and does not say private.
func tableSaysPublic(table []byte) bool {
	var identity struct {
		Private bool `json:"private"`
	}
	return json.Unmarshal(table, &identity) == nil && !identity.Private
}
