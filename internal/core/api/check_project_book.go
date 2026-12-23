package coreapi

// The rulebook a project's pin names, as a check reads it.

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinnedBook reads the rulebook the pin of l names, once no run is left open
// in it (refuseOpenRun). A book that cannot judge the project (bookReady) is
// ErrNotReady: nothing can be said against it. A pinned release's files are
// read as Load walked them (heldTree), and one that is not is refused.
func pinnedBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string) (BookReport, error) {
	if err := refuseOpenRun(ctx, p, l.Rulebook); err != nil {
		return BookReport{}, err
	}
	read, refused := heldRulebook(p, l)
	rep, err := LoadBookNamed(ctx, read, l.Rulebook, namesFile)
	if r := refused(); r != nil {
		return BookReport{}, r
	}
	if err != nil {
		return BookReport{}, err
	}
	if err := bookReady(rep, l); err != nil {
		return BookReport{}, err
	}
	return rep, nil
}

// bookReady is ErrNotReady when the rulebook the pin names cannot judge the
// project: it has findings or no rule, lacks a part or a kind the pin names,
// or a rule of the pinned parts gives a path that is not a glob it reads
// (globsUnread).
func bookReady(rep BookReport, l project.Loaded) error {
	if len(rep.Findings) > 0 {
		return fmt.Errorf("%w: the rulebook the pin names has %d finding(s), the first: %s: %s; run gragas check in it", ErrNotReady, len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	if len(rep.Book.Rules) == 0 {
		return fmt.Errorf("%w: the rulebook the pin names holds no rule", ErrNotReady)
	}
	if lacking := partsLacking(rep.Book, l.Pin.Parts()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the rulebook does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(rep.Book, l.Pin.Kinds()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the rulebook's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if rule, why := globsUnread(rep.Book, l.Pin.Parts()); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w; fix it in the rulebook", ErrNotReady, rule, why)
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
