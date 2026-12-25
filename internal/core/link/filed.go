package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Filed is an entry as one package holds it over one set of files: Files are
// the globs, from the repository's root, its rules hold in, none for the whole
// package, and Exempt the globs of the files its exemptions lift.
type Filed struct {
	Entry
	Files, Exempt []string
}

// Reach is what one package says of one rule: whether it is judged there at
// all, the globs of files it holds in, none for the whole package, and the
// globs of the files its exemptions lift. All count from the repository's root.
type Reach func(rule model.RuleID) (judged bool, files, exempt []string)

// ByFiles is entries as one package holds them. An entry is one item for each
// set of globs its rules hold in, with those rules alone, so a rule with its
// own paths never holds elsewhere. A rule that is not judged in the package is
// in no item, and an entry with no rule left is none.
//
// Unfinished: reach is not yet made from the apply function, and no caller
// sends these to build.
func ByFiles(reach Reach, entries []Entry) []Filed {
	var out []Filed
	for _, e := range entries {
		at := map[string]int{}
		for _, id := range e.Rules {
			judged, named, lifted := reach(id)
			if !judged {
				continue
			}
			files, exempt := globSet(named), globSet(lifted)
			key := strings.Join(files, "\x00") + "\x01" + strings.Join(exempt, "\x00")
			i, ok := at[key]
			if !ok {
				i, at[key] = len(out), len(out)
				item := e
				item.Rules = nil
				out = append(out, Filed{Entry: item, Files: files, Exempt: exempt})
			}
			out[i].Rules = append(out[i].Rules, id)
		}
	}
	return out
}

// globSet is globs sorted, each once, and never nil.
func globSet(globs []string) []string {
	return append([]string{}, slices.Compact(slices.Sorted(slices.Values(globs)))...)
}
