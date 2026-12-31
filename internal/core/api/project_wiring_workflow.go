package coreapi

// What init and upgrade say of the CI files a project has already: the whole
// workflow in place of its own file that does not run the line, and the calls
// that leave --ci out. The files are read and never run or written.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ownWorkflow is the GitHub workflow init names for the CI line.
const ownWorkflow = workflowsFolder + "/gragas.yml"

// OwnWorkflow is the path of the workflow gragas gives whole, by which the
// text form says why there is none.
const OwnWorkflow = ownWorkflow

// workflowsThere is what the CI files at places say to a person who sets the
// project up, added to out: the file ownWorkflow whole, where it is there, was
// read and no CI file runs the line; the first call without --ci of each; and
// what of them could not be judged. It answers whether a file has the line
// already. No workflow is given then: a second job that runs check would stand
// beside that one, and as for the weekly one, the project's CI is set up already
// and docs/checks.md holds the file. Where the line stands after a step that
// spoils it, and no other file runs it, the step is said, in the words of check.
// Below the repository's root there is no whole file, since its steps run at the
// root.
func (w wired) workflowsThere(words project.Words, places []string, out *model.ProjectWiring) bool {
	repo, folder := w.repo, "."
	if w.above != nil {
		repo, folder = w.above, w.below
	}
	if repo == nil {
		return false
	}
	seen := seeCI(words, repo, folder, places, checkInCI)
	out.Plain, out.Unjudged = seen.plain, seen.unjudged
	if seen.held == "" {
		out.Spoiled = seen.spoiled
	}
	there := seen.held != "" || seen.spoiled != ""
	if there {
		out.Files = slices.DeleteFunc(out.Files, func(f model.WiringFile) bool { return isWorkflow(f.File) })
	}
	if text := jobText(words, folder, seen); text != "" {
		out.Files = append(out.Files, model.WiringFile{File: ownWorkflow, Text: text, Instead: true})
	}
	return there
}

// ciAlone is what init says of the CI of the project of files, and nothing else
// of its wiring: its lines, with the whole workflow where init gives one, and
// what its CI files say. A CI that has the line already gets no line.
func ciAlone(ask ProjectWiringAsk, files wired) (model.ProjectWiring, error) {
	lines, err := ciLines(ask, files)
	if err != nil {
		return model.ProjectWiring{}, err
	}
	words := ask.Words.read
	out := model.ProjectWiring{Lines: lines, Files: newFiles(lines, files.workflow(words))}
	if files.workflowsThere(words, ask.Tiers.table.Wired[string(model.WiringCI)], &out) {
		out.Lines = nil
	}
	return out, nil
}

// jobText is the workflow whose job goes in ownWorkflow, "" where none does: the
// project is at its repository's root, that file is there, every CI file could be
// opened and none runs the line, or has it after a step that spoils it. init and
// check both ask it.
func jobText(words project.Words, folder string, seen ciSeen) string {
	if folder != "" && folder != "." || seen.held != "" || seen.spoiled != "" || len(seen.broken) > 0 || !slices.Contains(seen.read, ownWorkflow) {
		return ""
	}
	return words.Workflow
}

// wholeWorkflow is what the finding on the CI line says first where ownWorkflow is
// there: the line alone does not install the gragas the lock names.
func wholeWorkflow(words project.Words, folder string, seen ciSeen) string {
	if jobText(words, folder, seen) == "" {
		return ""
	}
	return "put the job gragas of the file init prints in " + ownWorkflow + ", as init says there, so that the gragas the lock names is installed, or "
}
