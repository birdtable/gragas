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
		"scopes.jsonl", "sources.jsonl", "tag_matchers.jsonl", "tag_relations.jsonl", "tags.jsonl", "tools.jsonl",
	}
}

// bookOthers are the other files at the folder's top: the book's own three and
// its licence, and those the old form kept, each of which is a finding.
func bookOthers() []string {
	return []string{
		RulebookFile, LockFile, AttributesFile, "LICENSE",
		IdentityFile, StructureFile, TermsFile, SourcesFile, DecisionsFile, ExclusionsFile,
	}
}

// pairsFolder holds the example pairs, under the rulebook's folder.
const pairsFolder = "pairs"

// listed refuses, by name, a file of the rulebook folder dir that has no place
// there. A source holds at its top the files of bookTables and bookOthers and
// no other. A release folder, which also says the tables release it holds,
// keeps files that are not tables there, its owner's package file among them,
// so there the tables alone are held to the list. One step down, a layer's
// folder holds no table but its rule files, and pairs/ none above an example.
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
		table := path.Ext(rest) == ".jsonl"
		depth := strings.Count(rest, "/")
		var bad bool
		switch {
		case depth == 0 && (slices.Contains(bookTables(), rest) || slices.Contains(release, rest) || slices.Contains(bookOthers(), rest)):
			bad = e.Dir || e.Link
		case depth == 0:
			bad = !e.Dir && (release == nil || table)
		case first(rest) == pairsFolder:
			bad = !e.Dir && table && depth < 3
		default:
			bad = !e.Dir && table && layers[first(rest)] && !ruleFile(dir, e.Path)
		}
		if bad {
			return fmt.Errorf("%w: %q is not a file a rulebook's folder holds there: take it out", ErrBadTables, e.Path)
		}
	}
	return nil
}

func first(p string) string {
	step, _, _ := strings.Cut(p, "/")
	return step
}
