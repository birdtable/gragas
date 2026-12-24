package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// counted is the files whose lines the count check reads: Go files, the
// tools' configs, ignore files and comment forms' files, in the tracked list.
func (a RepoAudit) counted(p string) bool {
	return strings.HasSuffix(p, ".go") || a.ignoreFile(p) || slices.ContainsFunc(a.Counting, func(c Counting) bool {
		return slices.Contains(c.Configs, path.Base(p)) || slices.ContainsFunc(c.Forms, func(f model.CommentForm) bool { return audit.ReadsForm(f, p) })
	})
}

// ignoreFile says whether p is a tool's ignore file.
func (a RepoAudit) ignoreFile(p string) bool {
	return slices.ContainsFunc(a.Counting, func(c Counting) bool {
		return slices.ContainsFunc(c.Ignores, func(name string) bool { return strings.EqualFold(path.Base(p), name) })
	})
}

// countedIn is the counted files of the merge base, each by git's id of its
// bytes, and the counted lines the head holds.
func (a RepoAudit) countedIn(files []model.Entry, takes []take) (object map[string]string, head []audit.Counted) {
	object = map[string]string{}
	for _, f := range files {
		if !f.Dir && !f.Link && a.counted(f.Path) {
			object[f.Path] = f.Object
		}
	}
	for _, t := range takes {
		if a.counted(t.Path) {
			head = append(head, t.Counted...)
		}
	}
	return object, head
}

// holding is the files of head with a line whose merge-base copy is needed.
func (a RepoAudit) holding(rules audit.RepoRules, head []audit.Counted) map[string]bool {
	holds := map[string]bool{}
	for _, c := range head {
		if rules.Counts(c) || a.Lines != nil && isIgnore(c) {
			holds[c.File] = true
		}
	}
	return holds
}
