package coreapi

// The .gitignore gragas keeps beside this machine's state file and the recorded
// runs, so that a plain git add of everything takes neither. init and upgrade write it
// where it is missing; from then on the file is the project's, no lock holds
// it and check says nothing of it.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	stateIgnorePath = ".gragas/.gitignore"
	stateIgnoreName = "state.json"
	holdsIgnoreName = "holds.json"
)

// runsIgnoreName is the folder of the recorded runs as that file names it.
func runsIgnoreName() string { return path.Base(proof.RunsDir) + "/" }

// stateIgnore is what stands at the .gitignore below folder: missing, so
// gragas writes it, or naming the state file already, the record of held rules
// and the recorded runs. A file that does not name one, and anything that cannot
// be read, a link or a folder among them, is none of these: it is left as it is,
// and the person is told the line.
func stateIgnore(tree port.Tree, root model.Root, folder string) (missing, state, holds, runs bool) {
	data, err := tree.Read(root, path.Join(folder, stateIgnorePath))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist), false, false, false
	}
	folderName := runsIgnoreName()
	return false, ignores(string(data), stateIgnoreName), ignores(string(data), holdsIgnoreName), ignores(string(data), folderName, strings.TrimSuffix(folderName, "/"))
}

// ignores is whether a .gitignore names the entry beside it that is spelled
// as one of names. git takes the last line that fits, so of a line that names
// it and one that takes the name back, the later one says which it is.
func ignores(data string, names ...string) bool {
	named := false
	for line := range strings.Lines(data) {
		// as git ends a line: a CR of a CRLF goes, then the spaces; a tab is
		// part of the name
		line = strings.TrimRight(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), " ")
		name, back := strings.CutPrefix(line, "!")
		if slices.Contains(names, strings.TrimPrefix(name, "/")) {
			named = !back
		}
	}
	return named
}

// stateIgnoreText is that file as gragas writes it.
func stateIgnoreText() string {
	return stateIgnoreName + "\n" + holdsIgnoreName + "\n" + runsIgnoreName() + "\n"
}

// stateIgnoreWrite is the write of that file below folder and the plan's line
// for it, and whether there is one to make: only where it is missing.
func stateIgnoreWrite(tree port.Tree, root model.Root, folder string) (model.Target, model.Change, bool) {
	if missing, _, _, _ := stateIgnore(tree, root, folder); !missing {
		return model.Target{}, model.Change{}, false
	}
	file := path.Join(folder, stateIgnorePath)
	return model.Target{Path: file, Data: []byte(stateIgnoreText())},
		model.Change{Entity: "file:" + file, Field: "content", After: "git does not take this machine's state file, " + stateIgnoreName + ", " + holdsIgnoreName + ", which check makes, or the folder " + runsIgnoreName()}, true
}
