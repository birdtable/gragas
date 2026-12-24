package coreapi

import (
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// race asks for a test run under the race detector where the project's Go code
// starts a goroutine, where a rule binds the key. A race run that another
// workflow or script holds is named and not judged.
func (r *repoRun) race(a RepoAudit, tracked []audit.Tracked) {
	if !r.rules.Has(audit.KeyRace) {
		return
	}
	if !a.TasksRead {
		r.leftOpen(audit.KeyRace)
		r.part(audit.KeyRace, "the task runner was not read, so no race run was asked for")
		return
	}
	read := audit.RaceRead{Raced: a.Raced, Unread: a.RaceUnread}
	var files []audit.GoFile
	skipped := false
	for _, t := range tracked {
		outside := path.Dir(t.Path) == ".github/workflows" || strings.HasSuffix(t.Path, ".sh")
		if t.Link || !audit.RaceFile(t.Path) && !outside {
			continue
		}
		if a.Exempt != nil {
			if until, ok := a.Exempt(r.rules[audit.KeyRace], t.Path); ok {
				r.part(audit.KeyRace, fmt.Sprintf("%s is exempt until %s and was not read", t.Path, until))
				skipped = true
				continue
			}
		}
		text, err := readCapped(a.Src, t.Path)
		switch {
		case err != nil:
			r.part(audit.KeyRace, t.Path+" could not be read")
			skipped = true
		case !outside:
			files = append(files, audit.ReadGoFile(t.Path, text))
		case !read.Raced && strings.Contains(text, "-race"):
			read.Unread = t.Path + " holds -race, and a run outside the tasks full and release is not judged"
		}
	}
	found, unchecked := audit.CheckRace(r.rules, files, read)
	r.Findings = append(r.Findings, found...)
	r.unfolded(unchecked)
	// An unparsed file is a row of its own beside the one that nothing was
	// found, so two rows are a file unread too.
	if audit.NothingAsked(unchecked) && (skipped || len(unchecked) > 1) {
		r.leftOpen(audit.KeyRace)
	}
}
