package project

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The verdicts as the rows of the project's tables name them.
const (
	AnswerApplies    = "applies"
	AnswerExempt     = "exempt"
	AnswerUndecided  = "undecided"
	AnswerOutOfScope = "out_of_scope"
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

// A GlobFileRow is a row of glob_files: a file a glob of rule_globs reaches.
type GlobFileRow struct {
	Glob string `json:"pattern"`
	Path string `json:"path"`
}

// Answered is rows with the answer of each rule in each package, whose parts
// and kinds are those of its package_tags rows, and the globs of files each
// answer turns on. Each glob is matched once against every file, from the
// repository's root, under which folder is the project's, so no row is per
// rule and file.
func Answered(rules []model.Rule, folder string, rows Rows, match Glob) Rows {
	scopes := map[int64]*Scope{}
	for _, p := range rows.Packages {
		scopes[p.ID] = &Scope{}
	}
	for _, t := range rows.PackageTags {
		s := scopes[t.Package]
		if s == nil {
			continue
		}
		if kind, ok := strings.CutPrefix(t.Tag, model.KindDimension+"."); ok {
			s.Kinds = append(s.Kinds, kind)
		} else {
			s.Parts = append(s.Parts, t.Tag)
		}
	}
	globs := map[string]bool{}
	for _, p := range rows.Packages {
		for _, r := range rules {
			a := scopes[p.ID].Applies(r)
			row := AnswerRow{Package: p.ID, Rule: string(r.ID)}
			switch a.Verdict {
			case InScope:
				row.Verdict = AnswerApplies
			case Exempt:
				row.Verdict, row.Reason = AnswerExempt, a.By.Reason
			case Undecided:
				row.Verdict = AnswerUndecided
			case OutOfScope:
				continue
			}
			rows.Answers = append(rows.Answers, row)
			if a.Verdict != InScope {
				continue
			}
			add := func(named []string, exemption bool) {
				for _, g := range slices.Compact(slices.Sorted(slices.Values(named))) {
					globs[g] = true
					rows.Globs = append(rows.Globs, AnswerGlobRow{Package: p.ID, Rule: row.Rule, Glob: g, Exemption: exemption})
				}
			}
			add(a.Files, false)
			var except []string
			for _, e := range a.Except {
				except = append(except, e.Paths...)
			}
			add(except, true)
		}
	}
	for _, g := range slices.Sorted(maps.Keys(globs)) {
		for _, f := range rows.Files {
			if reaches([]string{g}, path.Join(folder, f.Path), match) {
				rows.GlobFiles = append(rows.GlobFiles, GlobFileRow{Glob: g, Path: f.Path})
			}
		}
	}
	return rows
}
