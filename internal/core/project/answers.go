package project

import (
	"path"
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

// A FileExceptionRow is a row of file_exceptions: a file a rule that applies to
// its package does not judge.
type FileExceptionRow struct {
	Path    string `json:"path"`
	Rule    string `json:"rule_id"`
	Verdict string `json:"verdict"`
}

// Answered is rows with the answer of each rule in each package, whose parts
// and kinds are those of its package_tags rows, and the files each answer
// leaves out. folder is the project's, from the repository's root, which the
// globs count from.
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
	files := map[int64][]string{}
	for _, f := range rows.Files {
		files[f.Package] = append(files[f.Package], f.Path)
	}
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
			if a.Verdict != InScope || len(a.Files) == 0 && len(a.Except) == 0 {
				continue
			}
			for _, f := range files[p.ID] {
				switch a.File(path.Join(folder, f), match) {
				case Exempt:
					rows.Exceptions = append(rows.Exceptions, FileExceptionRow{Path: f, Rule: row.Rule, Verdict: AnswerExempt})
				case OutOfScope:
					rows.Exceptions = append(rows.Exceptions, FileExceptionRow{Path: f, Rule: row.Rule, Verdict: AnswerOutOfScope})
				case InScope, Undecided:
				}
			}
		}
	}
	return rows
}
