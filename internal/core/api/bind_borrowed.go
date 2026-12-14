package coreapi

// bind, rebind and unbind of a rule the rulebook borrows (S34, S70): a
// parent's rule in an overlay, read from the parent's bundle in the releases
// cache (A50), or an imported one. The lifecycle context decides; this file
// reads what it decides on and hands it in as arguments (arch.ports.8): the
// lender's rule with its bindings, the rulebook's own records of it, read by
// link, and link's Tighten as the guard, with the rank op of the installed
// plugin that serves the tool. A record is the rulebook's own, in bindings/, under its
// own prefix; the lender's rule is never written.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// borrows says whether id is a rule the book borrows: one it imported, or,
// in an overlay with a parent, one that is not its own. A rule of the book's
// own, and an id no rule of a book with no parent takes, are planned as the
// book's own, which refuses an id it does not hold.
func borrows(b model.Book, id model.RuleID) bool {
	if i := slices.IndexFunc(b.Rules, func(r model.Rule) bool { return r.ID == id }); i >= 0 {
		return b.Rules[i].Origin == model.Imported
	}
	return b.Identity.Kind == model.KindOverlay && b.Identity.Extends != nil
}

// importOf names the import a rule of the book came from: the one whose
// parts hold the rule's part.
func importOf(b model.Book, id model.RuleID) string {
	part, _, _ := strings.Cut(string(id), ".")
	for _, im := range b.Identity.Imports {
		if slices.Contains(im.Parts, part) {
			return "the import " + im.Rulebook + " " + im.Version
		}
	}
	return "an import"
}

// recordScope is the pattern of the records a plan of a borrowed rule's
// binding may write: a file directly in the book's bindings/, whose name only
// the plan knows. None for a plan that names no bindings folder.
func recordScope(f model.PlanFiles) []string {
	if f.Bindings == "" {
		return nil
	}
	return []string{f.Bindings + "/*.yaml"}
}

// recordFiles are the files of the records a delta writes, below the book's
// folder dir.
func recordFiles(dir string, d model.Delta) []string {
	var out []string
	for _, c := range d.Changes {
		if key, ok := strings.CutPrefix(c.Entity, "record:"); ok {
			out = append(out, path.Join(dir, key))
		}
	}
	return out
}
