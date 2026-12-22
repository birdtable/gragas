package coreapi

// The .gitignore gragas keeps beside this machine's state file, so that a
// plain git add of everything does not take it. init and upgrade write it
// where it is missing; from then on the file is the project's, no lock holds
// it and check says nothing of it.

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	stateIgnorePath = ".gragas/.gitignore"
	stateIgnoreName = "state.json"
)

// stateIgnore is what stands at the .gitignore below folder: missing, so
// gragas writes it, or naming the state file already. A file that does not
// name it, and anything that cannot be read, a link or a folder among them,
// is neither: it is left as it is, and the person is told the line.
func stateIgnore(tree port.Tree, root model.Root, folder string) (missing, names bool) {
	data, err := tree.Read(root, path.Join(folder, stateIgnorePath))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist), false
	}
	// git takes the last line that fits, so of a line that names the file and
	// one that takes the name back, the later one says which it is
	for line := range strings.Lines(string(data)) {
		// as git ends a line: a CR of a CRLF goes, then the spaces; a tab is
		// part of the name
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		switch strings.TrimPrefix(strings.TrimRight(line, " "), "/") {
		case stateIgnoreName:
			names = true
		case "!" + stateIgnoreName, "!/" + stateIgnoreName:
			names = false
		}
	}
	return false, names
}

// stateIgnoreWrite is the write of that file below folder and the plan's line
// for it, and whether there is one to make: only where it is missing.
func stateIgnoreWrite(tree port.Tree, root model.Root, folder string) (model.Target, model.Change, bool) {
	if missing, _ := stateIgnore(tree, root, folder); !missing {
		return model.Target{}, model.Change{}, false
	}
	file := path.Join(folder, stateIgnorePath)
	return model.Target{Path: file, Data: []byte(stateIgnoreName + "\n")},
		model.Change{Entity: "file:" + file, Field: "content", After: "git does not take this machine's state file, " + stateIgnoreName}, true
}
