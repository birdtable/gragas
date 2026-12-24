package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Verdict is what a rule's scope and exemptions say of it in one folder.
type Verdict int

// The verdicts of Applies.
const (
	// OutOfScope is a rule whose part, scope or kinds the folder does not
	// share: it is not judged there, and nothing says so, as a part the pin
	// does not name.
	OutOfScope Verdict = iota
	// InScope is a rule judged in the folder.
	InScope
	// Exempt is a rule in scope that one of its exemptions lifts: it is not
	// judged there, and the check counts it exempt.
	Exempt
	// Undecided is a rule whose answer turns on the kind, in a folder that
	// declares none: it is never counted as held.
	Undecided
)

// Applied is a rule's verdict in a folder and, when it is Exempt, the
// exemption that lifted it and what matched: the declared kind or the glob.
type Applied struct {
	Verdict Verdict
	By      model.Exemption
	Kind    string
	Path    string
}

// Glob says whether the slash path dir, relative to the repository's root
// ("" for the root), matches the glob of a rule's scope or exemption. The
// layer above gives the matcher, so a context keeps no copy of the grammar.
type Glob func(glob, dir string) bool

// Applies is the verdict on r in dir, a folder this scope is of:
//   - the rule's part, the first word of its id, is one of the scope's parts;
//   - each field its scope gives holds, and one it leaves out holds: parts
//     when one of them is the scope's, kinds when one of them is a kind the
//     scope declares, paths when one of them matches dir;
//   - then the first exemption whose given fields all hold lifts it: kinds
//     when the scope declares one of them, paths when one matches dir. An
//     exemption that gives neither lifts nothing;
//   - a rule that nothing else puts out or lifts, and whose scope or an
//     exemption names a kind, is Undecided where the scope declares none.
//
// A path is matched against the folder, since a config is judged for a
// folder, never per file.
func (s Scope) Applies(r model.Rule, dir string, match Glob) Applied {
	part, _, _ := strings.Cut(string(r.ID), ".")
	if !slices.Contains(s.Parts, part) {
		return Applied{}
	}
	if sc := r.Scope; sc != nil {
		if len(sc.Parts) > 0 && shared(sc.Parts, s.Parts) == "" {
			return Applied{}
		}
		if len(sc.Kinds) > 0 && len(s.Kinds) > 0 && shared(sc.Kinds, s.Kinds) == "" {
			return Applied{}
		}
		if len(sc.Paths) > 0 && matched(sc.Paths, dir, match) == "" {
			return Applied{}
		}
	}
	undecided := len(s.Kinds) == 0 && r.Scope != nil && len(r.Scope.Kinds) > 0
	for _, e := range r.Exemptions {
		if len(e.Kinds) == 0 && len(e.Paths) == 0 {
			continue
		}
		kind, glob := shared(e.Kinds, s.Kinds), matched(e.Paths, dir, match)
		if (len(e.Kinds) == 0 || kind != "") && (len(e.Paths) == 0 || glob != "") {
			return Applied{Verdict: Exempt, By: e, Kind: kind, Path: glob}
		}
		if len(s.Kinds) == 0 && len(e.Kinds) > 0 && (len(e.Paths) == 0 || glob != "") {
			undecided = true
		}
	}
	if undecided {
		return Applied{Verdict: Undecided}
	}
	return Applied{Verdict: InScope}
}

// shared is the first of named that have holds, "" when none does.
func shared(named, have []string) string {
	for _, n := range named {
		if slices.Contains(have, n) {
			return n
		}
	}
	return ""
}

// matched is the first of globs that dir matches, "" when none does or no
// matcher is given.
func matched(globs []string, dir string, match Glob) string {
	if match == nil {
		return ""
	}
	for _, g := range globs {
		if match(g, dir) {
			return g
		}
	}
	return ""
}
