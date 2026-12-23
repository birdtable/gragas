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
	for _, t := range tracked {
		if t.Link || !audit.NodeMajorFile(t.Path) {
			continue
		}
		if a.Exempt != nil {
			if until, ok := a.Exempt(r.rules[audit.KeyNodeMajor], t.Path); ok {
				r.part(audit.KeyNodeMajor, fmt.Sprintf("%s is exempt until %s and was not compared", t.Path, until))
				continue
			}
		}
		text, err := readCapped(a.Src, t.Path)
		if err != nil {
			r.part(audit.KeyNodeMajor, t.Path+" could not be read and was not compared")
			continue
		}
		files = append(files, audit.NodeFile{Path: t.Path, Text: text})
	}
	found, unchecked := audit.CheckNodeMajor(r.rules, files)
	r.Findings = append(r.Findings, found...)
	r.unfolded(unchecked)
}
