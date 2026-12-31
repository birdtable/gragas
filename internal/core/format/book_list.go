package format

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// bookTables are the tables a rulebook's folder holds at its top, by file
// name. What gragas works out itself is on no such list: it is never read
// from a rulebook's folder.
func bookTables() []string {
	return []string{
		"checkers.jsonl", "decisions.jsonl", "dimensions.jsonl", HistoryFile, "places.jsonl", "scope_tags.jsonl",
		"scopes.jsonl", "sources.jsonl", "tag_matchers.jsonl", "tag_relations.jsonl", "tags.jsonl", "terms.jsonl", "tools.jsonl",
	}
}

// bookOthers are the other files at the folder's top: the book's own, its
// withdrawn list at either name, its licence, and those the old form kept, each
// of which is a finding.
func bookOthers() []string {
	return []string{
		RulebookFile, LockFile, AttributesFile, WithdrawnFile, OldWithdrawnFile, "LICENSE",
		IdentityFile, StructureFile, TermsFile, SourcesFile, DecisionsFile, ExclusionsFile,
	}
}

// gitName is git's own at the top of a source: a folder in a repository, and a
// file in a linked worktree or a submodule. No table is read from either.
const gitName = ".git"

// pairsFolder holds the example pairs, under the rulebook's folder.
const pairsFolder = "pairs"

// listed refuses, by name, a file of the rulebook folder dir that has no place
// there. A source holds at its top the files of bookTables and bookOthers and
// no other, and git's own beside them, which nothing reads. A release folder,
// which also says the tables release it holds, keeps files that are not tables
// there, its owner's package file among them, so there the tables alone are held
// to the list. One step down, a layer's folder holds no table but its rule files,
// and pairs/ none above an example.
func listed(dir string, entries []model.Entry, release []string) error {
	layers := map[string]bool{}
	for _, e := range entries {
		if rest, under := Below(dir, e.Path); under && !e.Dir && (ruleSteps(dir, e.Path) != nil || path.Base(rest) == GuideFile && strings.Count(rest, "/") == 2) {
			layers[first(rest)] = true
		}
	}
	for _, e := range entries {
		rest, under := Below(dir, e.Path)
		if !under {
			continue
		}
		depth := strings.Count(rest, "/")
		bad := misplaced(dir, e, rest, release, layers)
		// a file of a listed name that a commit holds as a link is named as a
		// link, as a read of it on disk names it
		if bad && e.Link && depth == 0 && slices.Contains(bookTables(), rest) {
			return fmt.Errorf("%w: %q is a link, and no link is followed in a rulebook's folder: take it out", ErrBadTables, e.Path)
		}
		if bad {
			return fmt.Errorf("%w: %q is not a file a rulebook's folder holds there: take it out", ErrBadTables, e.Path)
		}
	}
	return nil
}

// misplaced is whether e, at rest under the folder, is what the folder does not
// hold there.
func misplaced(dir string, e model.Entry, rest string, release []string, layers map[string]bool) bool {
	table := path.Ext(rest) == ".jsonl"
	depth := strings.Count(rest, "/")
	switch {
	case depth == 0 && (slices.Contains(bookTables(), rest) || slices.Contains(release, rest) || slices.Contains(bookOthers(), rest)):
		return e.Dir || e.Link
	case release == nil && rest == gitName:
		// the disk lists a link as Special, and a commit as Link
		return e.Link || e.Special
	case depth == 0:
		return !e.Dir && (release == nil || table)
	case first(rest) == pairsFolder:
		return !e.Dir && table && depth < 3
	default:
		return !e.Dir && table && layers[first(rest)] && !ruleFile(dir, e.Path)
	}
}

func first(p string) string {
	step, _, _ := strings.Cut(p, "/")
	return step
}
