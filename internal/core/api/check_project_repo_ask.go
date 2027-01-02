package coreapi

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/core/audit"
)

// repoAsk is the project check's ask and the release the repository checks
// read its shipped files from.
type repoAsk struct {
	ProjectAsk
	rulebook releaseAt
	// tasksRead and race are what the tier contract's read said of -race.
	tasksRead bool
	race      audit.RaceRead
	// targets answers what a task or a make target runs
	targets func(fs.FS) func(tool, name string) (audit.Target, string)
	// apart are the projects of their own below this one.
	apart []string
	// lines is given the tools' ignore comments, for suppressionChecks
	lines *ignoreLines
	bare  map[string]bareBuild
	// cleared answers a rule that an exemption or a skip leaves out of the
	// whole project
	cleared func(rule string) (string, bool)
}

// listed is the names list the book's load read, nil for none.
func (r BookReport) listed() NameList {
	if r.names == nil {
		return nil
	}
	return r.names
}
