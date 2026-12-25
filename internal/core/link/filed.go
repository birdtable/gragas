package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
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

// ReachOf is the Reach of a package of scope, as the apply function answers
// each rule of rules there. A rule that is undecided is not judged.
func ReachOf(scope project.Scope, rules map[model.RuleID]model.Rule) Reach {
	return func(id model.RuleID) (bool, []string, []string) {
		a := scope.Applies(rules[id])
		var lifted []string
		for _, e := range a.Except {
			lifted = append(lifted, e.Paths...)
		}
		return a.Verdict == project.InScope, a.Files, lifted
	}
}

// ReleaseReach is the Reach of a release's one package at the root: every rule
// of rules is judged, in the files the rule itself names. An exemption lifts
// files only where it names paths and no kind or tag, for one that does holds
// for some projects and the release is for all of them.
func ReleaseReach(rules map[model.RuleID]model.Rule) Reach {
	return func(id model.RuleID) (bool, []string, []string) {
		r := rules[id]
		var files, lifted []string
		if r.Scope != nil {
			files = r.Scope.Paths
		}
		for _, e := range r.Exemptions {
			if len(e.Kinds) == 0 && len(e.Tags) == 0 {
				lifted = append(lifted, e.Paths...)
			}
		}
		return true, files, lifted
	}
}

// ByFiles is entries as one package holds them. An entry is one item for each
// set of globs its rules hold in, with those rules alone, so a rule with its
// own paths never holds elsewhere. A rule that is not judged in the package is
// in no item, and an entry with no rule left is none.
//
// Unfinished: no caller sends these to build.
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
