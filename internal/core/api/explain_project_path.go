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

// appliesTo is whether the rule of row applies to a path: in scope when the
// scope matches one of cands, and not exempt when no exemption matches one of
// lifted. A folder's are the folder itself. A file's cands are the file and its
// folder, and its lifted is its package's folder, as check judges it. The two
// are judged apart.
func appliesTo(sc project.Scope, row project.IndexRow, cands, lifted []string) bool {
	scoped := model.Rule{ID: model.RuleID(row.ID), Scope: &model.RuleScope{Parts: row.ScopeParts, Paths: row.Scope, Kinds: row.ScopeKinds}}
	exempted := model.Rule{ID: model.RuleID(row.ID)}
	for _, e := range row.Exemptions {
		exempted.Exemptions = append(exempted.Exemptions, model.Exemption{Paths: e.Paths, Kinds: e.Kinds})
	}
	judged := func(r model.Rule, at []string, v project.Verdict) bool {
		return slices.ContainsFunc(at, func(c string) bool { return sc.Applies(r, c, folderGlob).Verdict == v })
	}
	return judged(scoped, cands, project.InScope) && !judged(exempted, lifted, project.Exempt)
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
