package coreapi

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// What the CI look reads below the steps of the workflows: the files their
// calls reach, and the calls it does not follow.

// unlinked reads a file of repo that is no link and below none, up to the cap.
func unlinked(repo fs.FS) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		if _, err := fs.Stat(repo, name); err == nil && linkedAt(repo, name) {
			return nil, errors.New("it is a link, or stands below one, which gragas does not follow")
		}
		text, err := readCapped(repo, name)
		return []byte(text), err
	}
}

// unknownCall is a call gragas does not follow, in the workflow it stands in.
type unknownCall struct {
	workflow string
	project.CIUnknown
}

// notChecked says that whether CI runs tool, which holds the rules, cannot be
// told.
func (u unknownCall) notChecked(mask func(string) string, tool string, rules []model.RuleID) model.NotChecked {
	return model.NotChecked{Msg: "whether CI runs " + mask(tool) + ", which holds " + joinRules(rules) + ", cannot be told: " +
		mask(u.workflow) + ":" + strconv.Itoa(u.CallLine) + " calls " + strconv.Quote(shownWiring(mask, u.Call)) + ", which gragas does not follow, and " +
		mask(u.File) + ":" + strconv.Itoa(u.FileLine) + " names it; it is not counted as held"}
}

// unknownInCI is the first such call of the workflows of files that goes to a
// file naming word.
func unknownInCI(words project.Words, repo fs.FS, folder string, files []string, word string) (unknownCall, bool) {
	read := unlinked(repo)
	for _, file := range files {
		if !isWorkflow(file) {
			continue
		}
		data, err := read(file)
		if err != nil {
			continue // seeCI has said so
		}
		if at, ok := words.ReadCIUnknown(read, folder, data, word); ok {
			return unknownCall{file, at}, true
		}
	}
	return unknownCall{}, false
}

// calledInCI is the first workflow of files with a job whose calls reach
// command, or else the first call of any of them that was not followed.
func calledInCI(words project.Words, repo fs.FS, folder string, files []string, command string) (held string, out project.CICalled) {
	read := unlinked(repo)
	for _, file := range files {
		if !isWorkflow(file) {
			continue
		}
		data, err := read(file)
		if err != nil {
			continue // seeCI has said so
		}
		called := words.ReadCICalls(read, folder, file, data, command)
		if called.Held {
			return file, called
		}
		if out.Why == "" {
			out = called
		}
	}
	return "", out
}
