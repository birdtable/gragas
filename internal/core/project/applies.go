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

// Applied is a rule's verdict in a folder. By, Kinds are the exemption that
// lifted an Exempt rule and, where it names kinds, the declared kinds it
// covers; By.Reason is also why a LeftOut rule is left out. Files are the globs a
// rule scoped by files holds in, and Except the exemptions that take files
// away from an InScope one.
type Applied struct {
	Verdict Verdict
	By      model.Exemption
	Kinds   []string
	Files   []string
	Except  []model.Exemption
	// skipped are the lines of skip that leave this InScope rule out of their
	// paths alone.
	skipped []model.Skip
}

// Glob says whether the slash path at, relative to the repository's root,
// matches the glob of a rule's scope or exemption. The layer above gives the
// matcher, so a context keeps no copy of the grammar.
type Glob func(glob, at string) bool

// Applies is the verdict on r in a folder this scope is of:
//   - the rule's part, the first word of its id, is one of the scope's parts;
//   - its scope's parts, kinds and tags of each other dimension, when it gives
//     them, share one with the scope's;
//   - then the first exemption with no paths whose kinds and tags hold lifts
//     it, and one with paths takes away those files. Its kinds hold where they
//     cover every kind the scope declares, each by itself or by a kind it
//     implies; its tags hold as a scope's do. An exemption that gives nothing
//     lifts nothing;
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
	whole, partly := s.skips(r.ID)
	if whole != "" {
		return Applied{Verdict: LeftOut, By: model.Exemption{Reason: whole}}
	}
	out.skipped = partly
	undecided := len(s.Kinds) == 0 && r.Scope != nil && len(r.Scope.Kinds) > 0
	for _, e := range r.Exemptions {
		kinds, covered := s.covered(e.Kinds)
		switch {
		case len(e.Kinds) == 0 && len(e.Paths) == 0 && len(e.Tags) == 0:
		case !s.has(e.Tags):
		case len(e.Kinds) > 0 && len(s.Kinds) == 0:
			undecided = true
		case len(e.Kinds) > 0 && !covered:
		case len(e.Paths) > 0:
			out.Except = append(out.Except, e)
		default:
			return Applied{Verdict: Exempt, By: e, Kinds: kinds}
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
	if _, out := a.LeftOutAt(file); out {
		return LeftOut
	}
	for _, e := range a.Except {
		if reaches(e.Paths, file, match) {
			return Exempt
		}
	}
	return InScope
}

// LeftOutAt says whether a line of skip leaves the rule out at the path at,
// from the repository's root, and why.
func (a Applied) LeftOutAt(at string) (string, bool) {
	for _, k := range a.skipped {
		if slices.ContainsFunc(k.In, func(in string) bool { return at == in || strings.HasPrefix(at, in+"/") }) {
			return skipReason(k), true
		}
	}
	return "", false
}

// Under is s under the lines of skip of the project in folder, judged on day,
// each rule of a line by its id (SkipsByRuleID). A line with an until that day
// cannot be judged against leaves out nothing.
func (s Scope) Under(folder string, skips []model.Skip, day string) Scope {
	s.Day, s.Skips = day, slices.Clone(skips)
	for i, k := range s.Skips {
		in := slices.Clone(k.In)
		for j := range in {
			in[j] = path.Join(folder, in[j])
		}
		s.Skips[i].In = in
	}
	return s
}

// skips is why a line leaves rule out of the whole project, "" where none does,
// and the lines that leave it out of their paths alone.
func (s Scope) skips(rule model.RuleID) (string, []model.Skip) {
	var partly []model.Skip
	for _, k := range s.Skips {
		switch {
		case len(k.In) == 0 && SkipMisses(k, rule, "", s.Day) == "":
			return skipReason(k), nil
		case len(k.In) > 0 && SkipMisses(k, rule, k.In[0], s.Day) == "":
			partly = append(partly, k)
		}
	}
	return "", partly
}

func skipReason(k model.Skip) string {
	if k.Reason == "" {
		return NoReason
	}
	return k.Reason
}

// NoReason is said where a line of skip gives none.
const NoReason = "no reason given"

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

// covered is whether named covers every kind s declares, by the kind itself or
// by one it implies, and the declared kinds it does so for. A scope whose kinds
// are all implied by another tag is covered where named holds one of them.
func (s Scope) covered(named []string) ([]string, bool) {
	one := shared(named, s.Kinds)
	if one == "" {
		return nil, false
	}
	var declared []string
	for _, k := range s.Kinds {
		if slices.Contains(s.implied, k) {
			continue
		}
		if !slices.Contains(named, k) && shared(named, s.under[k]) == "" {
			return nil, false
		}
		declared = append(declared, k)
	}
	if len(declared) == 0 {
		declared = []string{one}
	}
	return declared, true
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
