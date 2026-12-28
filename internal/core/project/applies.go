package project

import (
	"path"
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
	// LeftOut is a rule the project leaves out by a line of its own, listed for
	// as long as the line stands.
	LeftOut
	// NotTaken is a rule the project does not take from its rulebook.
	NotTaken
	// Tie is a rule two equal lines of the project answer differently: it is
	// asked, and never counted as held.
	Tie
)

// Applied is a rule's verdict in a folder. By, Kind are the exemption that
// lifted an Exempt rule and the declared kind that did; By.Reason is also why
// a LeftOut rule is left out. Files are the globs a
// rule scoped by files holds in, and Except the exemptions that take files
// away from an InScope one.
type Applied struct {
	Verdict Verdict
	By      model.Exemption
	Kind    string
	Files   []string
	Except  []model.Exemption
}

// Glob says whether the slash path at, relative to the repository's root,
// matches the glob of a rule's scope or exemption. The layer above gives the
// matcher, so a context keeps no copy of the grammar.
type Glob func(glob, at string) bool

// Applies is the verdict on r in a folder this scope is of:
//   - the rule's part, the first word of its id, is one of the scope's parts;
//   - its scope's parts, kinds and tags of each other dimension, when it gives
//     them, share one with the scope's;
//   - then the first exemption with no paths whose kinds and tags the scope
//     declares so lifts it, and one with paths takes away those files. An
//     exemption that gives nothing lifts nothing;
//   - a rule that nothing else puts out or lifts, and whose scope or an
//     exemption names a kind, is Undecided where the scope declares none.
//
// Files never put a folder out: they are answered in Files and Except, and
// File judges one.
func (s Scope) Applies(r model.Rule) Applied {
	part, _, _ := strings.Cut(string(r.ID), ".")
	if !slices.Contains(s.Parts, part) {
		return Applied{}
	}
	out := Applied{Verdict: InScope}
	if sc := r.Scope; sc != nil {
		if len(sc.Parts) > 0 && shared(sc.Parts, s.Parts) == "" {
			return Applied{}
		}
		if len(sc.Kinds) > 0 && len(s.Kinds) > 0 && shared(sc.Kinds, s.Kinds) == "" {
			return Applied{}
		}
		if !s.has(sc.Tags) {
			return Applied{}
		}
		out.Files = sc.Paths
	}
	undecided := len(s.Kinds) == 0 && r.Scope != nil && len(r.Scope.Kinds) > 0
	for _, e := range r.Exemptions {
		kind := shared(e.Kinds, s.Kinds)
		switch {
		case len(e.Kinds) == 0 && len(e.Paths) == 0 && len(e.Tags) == 0:
		case !s.has(e.Tags):
		case len(e.Kinds) > 0 && len(s.Kinds) == 0:
			undecided = true
		case len(e.Kinds) > 0 && kind == "":
		case len(e.Paths) > 0:
			out.Except = append(out.Except, e)
		default:
			return Applied{Verdict: Exempt, By: e, Kind: kind}
		}
	}
	if undecided {
		return Applied{Verdict: Undecided}
	}
	return out
}

// File is the verdict on one file, a slash path from the repository's root, of
// the folder a was answered for. A glob reaches a file when it matches the file
// or the folder that holds it.
func (a Applied) File(file string, match Glob) Verdict {
	if a.Verdict != InScope {
		return a.Verdict
	}
	if len(a.Files) > 0 && !reaches(a.Files, file, match) {
		return OutOfScope
	}
	for _, e := range a.Except {
		if reaches(e.Paths, file, match) {
			return Exempt
		}
	}
	return InScope
}

// reaches is whether one of globs matches file or the folder that holds it.
func reaches(globs []string, file string, match Glob) bool {
	up := path.Dir(file)
	if up == "." {
		up = ""
	}
	return slices.ContainsFunc(globs, func(g string) bool { return match(g, file) || match(g, up) })
}

// has is whether, for each dimension that named gives a tag of, s declares one
// of those tags.
func (s Scope) has(named []string) bool {
	held := map[string]bool{}
	for _, t := range named {
		dimension, _, _ := strings.Cut(t, ":")
		held[dimension] = held[dimension] || slices.Contains(s.Tags, t)
	}
	for _, ok := range held {
		if !ok {
			return false
		}
	}
	return true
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
