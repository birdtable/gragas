package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/audit"
)

// nodeMajor holds the tracked declarations of a Node version to one major,
// where a rule binds the key: with none, nothing is read and nothing is said.
// A file a live exemption row covers is left out of the comparison and named,
// which is how two services meant to differ are told apart from a mistake.
func (r *repoRun) nodeMajor(a RepoAudit, tracked []audit.Tracked) {
	if !r.rules.Has(audit.KeyNodeMajor) {
		return
	}
	var files []audit.NodeFile
	skipped := false
	for _, t := range tracked {
		if t.Link || !audit.NodeMajorFile(t.Path) {
			continue
		}
		if a.Exempt != nil {
			if until, ok := a.Exempt(r.rules[audit.KeyNodeMajor], t.Path); ok {
				r.part(audit.KeyNodeMajor, fmt.Sprintf("%s is exempt until %s and was not compared", t.Path, until))
				skipped = true
				continue
			}
		}
		text, err := readCapped(a.Src, t.Path)
		if err != nil {
			r.part(audit.KeyNodeMajor, t.Path+" could not be read and was not compared")
			skipped = true
			continue
		}
		files = append(files, audit.NodeFile{Path: t.Path, Text: text})
	}
	found, unchecked := audit.CheckNodeMajor(r.rules, files)
	r.Findings = append(r.Findings, found...)
	r.unfolded(unchecked)
	// A declaration that could not be read is a row of its own beside the one
	// that too few were, so two rows are a declaration unread too.
	if audit.NothingAsked(unchecked) && (skipped || len(unchecked) > 1) {
		r.leftOpen(audit.KeyNodeMajor)
	}
}
