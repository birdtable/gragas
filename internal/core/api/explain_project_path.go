package coreapi

// What of the index applies to a path, and the answer a path is given.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// appliesTo is whether the rule of row applies in the package sc is of: to
// file, when one is asked, and to the package when file is "".
func appliesTo(sc project.Scope, row project.IndexRow, folder, file string) bool {
	r := ruleOfIndexed(row)
	a := sc.Applies(r)
	if file == "" {
		return a.Verdict == project.InScope
	}
	return a.File(file, project.InFolder(folder, folderGlob)) == project.InScope
}

// leftOutAt is whether a line of skip leaves the rule of row out at the path
// rel.
func leftOutAt(sc project.Scope, row project.IndexRow, rel string) bool {
	_, out := sc.Applies(ruleOfIndexed(row)).LeftOutAt(rel)
	return out
}

// namedRows are each row's rule, as ruleOfIndexed gives it.
func namedRows(rows []project.IndexRow) []model.Rule {
	out := make([]model.Rule, len(rows))
	for i, row := range rows {
		out[i] = ruleOfIndexed(row)
	}
	return out
}

// ruleOfIndexed is what row indexes of its rule: the names a line of take or skip
// finds it by, its scope and its exemptions.
func ruleOfIndexed(row project.IndexRow) model.Rule {
	r := model.Rule{ID: model.RuleID(row.ID), Scope: &model.RuleScope{Parts: row.ScopeParts, Paths: row.Scope, Kinds: row.ScopeKinds, Tags: row.ScopeTags}}
	for _, a := range row.Aliases {
		r.Aliases = append(r.Aliases, model.RuleID(a))
	}
	for _, s := range row.Subjects {
		r.Tags = append(r.Tags, model.RuleTag{Dimension: model.SubjectDimension, Tag: s})
	}
	for _, e := range row.Exemptions {
		r.Exemptions = append(r.Exemptions, model.Exemption{Paths: e.Paths, Kinds: e.Kinds, Tags: e.Tags})
	}
	return r
}

// undecidedFor is whether sc cannot say if the rule of row applies to file,
// a rule whose paths leave the file out excepted.
func undecidedFor(sc project.Scope, row project.IndexRow, folder, file string) bool {
	// a proposed rule is held to nothing, as check and status have it (scopeBook)
	if row.Standing == string(model.StandingProposed) || sc.Applies(ruleOfIndexed(row)).Verdict != project.Undecided {
		return false
	}
	in := project.Applied{Verdict: project.InScope, Files: row.Scope}
	return file == "" || in.File(file, project.InFolder(folder, folderGlob)) == project.InScope
}

// dirsOf are what a rule's globs are matched against for rel: a folder is
// itself; a file, written or not, is itself and the folder it is in, so a file
// glob and a folder glob both reach it. A path typed with a trailing slash
// (isDir) names a folder.
func (r *projectRead) dirsOf(rel string, isDir bool) ([]string, error) {
	if rel == "" {
		return []string{""}, nil
	}
	entry, err := r.p.Tree.Stat(r.l.Root, rel)
	up := path.Dir(rel)
	if up == "." {
		up = ""
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if isDir {
			return []string{rel}, nil
		}
		return []string{rel, up}, nil
	case err != nil:
		return nil, fmt.Errorf("look for %s: %w", rel, err)
	case entry.Dir:
		return []string{rel}, nil
	}
	return []string{rel, up}, nil
}

// pathRules are the rows as the rules a path answers with, each with the
// tools that hold it and by which keys, in the index's order.
func pathRules(rows []project.IndexRow) []model.PathRule {
	out := []model.PathRule{}
	for _, row := range rows {
		pr := model.PathRule{Rule: model.RuleID(row.ID), Statement: row.Statement, Status: row.Standing, HeldBy: []model.HeldBy{}}
		for _, e := range row.Entries {
			tool, key, _ := strings.Cut(e, ":")
			i := slices.IndexFunc(pr.HeldBy, func(h model.HeldBy) bool { return h.Tool == tool })
			if i < 0 {
				pr.HeldBy = append(pr.HeldBy, model.HeldBy{Tool: tool, Keys: []string{}})
				i = len(pr.HeldBy) - 1
			}
			pr.HeldBy[i].Keys = append(pr.HeldBy[i].Keys, key)
		}
		out = append(out, pr)
	}
	return out
}
