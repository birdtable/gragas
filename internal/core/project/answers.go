package project

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// The verdicts as the rows of the project's tables name them.
const (
	AnswerApplies    = "applies"
	AnswerExempt     = "exempt"
	AnswerUndecided  = "undecided"
	AnswerOutOfScope = "out_of_scope"
	AnswerLeftOut    = "left_out"
	AnswerNotTaken   = "not_taken"
	AnswerTie        = "tie"
)

// An AnswerRow is a row of rule_answers: what Scope.Applies says of a rule in
// a package. A rule out of scope there has no row.
type AnswerRow struct {
	Package int64  `json:"package_id"`
	Rule    string `json:"rule_id"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitempty"`
}

// An AnswerGlobRow is a row of rule_globs: a glob of files that a rule which
// applies to a package holds in, or that an exemption takes away there.
type AnswerGlobRow struct {
	Package   int64  `json:"package_id"`
	Rule      string `json:"rule_id"`
	Glob      string `json:"pattern"`
	Exemption bool   `json:"is_exemption"`
}

// A GlobFileRow is a row of glob_files: a file that a glob of rule_globs, or a
// pattern of a rule's files, reaches.
type GlobFileRow struct {
	Glob string `json:"pattern"`
	Path string `json:"path"`
}

// Answered is rows with the answer of each rule in each of pkgs, in the scope
// scopeOf gives its tags, and the globs of files each answer
// turns on. Each glob is matched once against every file, from the repository's
// root, under which folder is the project's, so no row is per rule and file.
func Answered(rules []model.Rule, folder string, pkgs []Package, scopeOf func(tags []string) Scope, rows Rows, match Glob) Rows {
	match = InFolder(folder, match)
	globs := map[string]bool{}
	held := map[int64][]string{}
	for _, f := range rows.Files {
		held[f.Package] = append(held[f.Package], path.Join(folder, f.Path))
	}
	for _, p := range pkgs {
		scope := scopeOf(p.Tags)
		for _, r := range rules {
			a := scope.Applies(r)
			at := path.Join(folder, p.Path)
			if why, out := a.LeftOutAt(at); out {
				a = Applied{Verdict: LeftOut, By: model.Exemption{Reason: why}}
			} else if !a.TakenAt(at, held[p.ID]) {
				a = Applied{Verdict: NotTaken}
			}
			rows.answer(p.ID, string(r.ID), a, globs)
		}
	}
	named := make([]string, 0, len(globs))
	for g := range globs {
		named = append(named, g)
	}
	slices.Sort(named)
	for _, g := range named {
		for _, f := range rows.Files {
			if reaches([]string{g}, path.Join(folder, f.Path), match) {
				rows.GlobFiles = append(rows.GlobFiles, GlobFileRow{Glob: g, Path: f.Path})
			}
		}
	}
	return rows
}

// PatternFiles adds to the glob files of rows, which Answered made, those each
// of patterns reaches: the patterns of the rules' own files, each once, matched
// as Answered matches a glob. One outside the grammar reaches every file, so
// that a review asks a rule too many and never one too few.
func PatternFiles(patterns []string, folder string, rows Rows, match Glob) Rows {
	match = InFolder(folder, match)
	held := map[string]bool{}
	for _, g := range rows.Globs {
		held[g.Glob] = true
	}
	for _, g := range patterns {
		_, unread := pathglob.Parse(g)
		if held[g] && unread == nil {
			continue
		}
		for _, f := range rows.Files {
			if unread != nil || reaches([]string{g}, path.Join(folder, f.Path), match) {
				rows.GlobFiles = append(rows.GlobFiles, GlobFileRow{Glob: g, Path: f.Path})
			}
		}
	}
	return rows
}

// answer adds the rows of one rule in one package, and its globs to globs.
func (rows *Rows) answer(pkg int64, rule string, a Applied, globs map[string]bool) {
	row := AnswerRow{Package: pkg, Rule: rule}
	switch a.Verdict {
	case InScope:
		row.Verdict = AnswerApplies
	case Exempt:
		row.Verdict, row.Reason = AnswerExempt, a.By.Reason
	case Undecided:
		row.Verdict = AnswerUndecided
	case LeftOut:
		row.Verdict, row.Reason = AnswerLeftOut, a.By.Reason
	case NotTaken:
		row.Verdict = AnswerNotTaken
	case Tie:
		row.Verdict = AnswerTie
	case OutOfScope:
		return
	}
	rows.Answers = append(rows.Answers, row)
	if a.Verdict != InScope {
		return
	}
	add := func(named []string, exemption bool) {
		for _, g := range slices.Compact(slices.Sorted(slices.Values(named))) {
			globs[g] = true
			rows.Globs = append(rows.Globs, AnswerGlobRow{Package: pkg, Rule: rule, Glob: g, Exemption: exemption})
		}
	}
	add(a.Files, false)
	var except []string
	for _, e := range a.Except {
		except = append(except, e.Paths...)
	}
	add(except, true)
}
