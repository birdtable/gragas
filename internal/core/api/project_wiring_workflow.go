package coreapi

// What init says of the CI files a project has already: the whole workflow in
// place of its own file that does not run the line, and the calls that leave
// --ci out. The files are read and never run or written.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ownWorkflow is the GitHub workflow init names for the CI line.
const ownWorkflow = workflowsFolder + "/gragas.yml"

// workflowsThere is what the CI files at places say to a person who sets the
// project up, added to out: the file ownWorkflow whole, where it is there, was
// read and no CI file runs the line; the first call without --ci of each; and
// what of them could not be judged. Where a file has the line after a step that
// spoils it, that step is said, in the words of check, and no workflow is given:
// a second job would stand beside the one that has the line. Below the
// repository's root there is no whole file, since its steps run at the root.
func (w wired) workflowsThere(words project.Words, places []string, out *model.ProjectWiring) {
	repo, folder := w.repo, "."
	if w.above != nil {
		repo, folder = w.above, w.below
	}
	if repo == nil {
		return
	}
	seen := seeCI(words, repo, folder, places, checkInCI)
	out.Plain, out.Unjudged = seen.plain, seen.unjudged
	if seen.held == "" && seen.spoiled != "" {
		out.Spoiled = seen.spoiled
		out.Files = slices.DeleteFunc(out.Files, func(f model.WiringFile) bool { return isWorkflow(f.File) })
	}
	if text := jobText(words, folder, seen); text != "" {
		out.Files = append(out.Files, model.WiringFile{File: ownWorkflow, Text: text, Instead: true})
	}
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
