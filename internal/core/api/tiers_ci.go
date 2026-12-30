package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// workflowsFolder is where a repository's GitHub Actions workflows are.
const workflowsFolder = ".github/workflows"

// ciRuns answers what the workflows of repo say of a command: that one holds
// it, else the first reason none does, as a row or a finding may say it. A
// workflow gragas cannot read is a reason where atBase has it, or is nil.
func ciRuns(words project.Words, repo fs.FS, names *format.Names, atBase func() flowsAt) func(command string) audit.CIRead {
	return func(command string) audit.CIRead {
		entries, err := fs.ReadDir(repo, workflowsFolder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			out := audit.CIRead{Files: 1}
			sinceBase(&out, names, []unreadFlow{{workflowsFolder, workflowsFolder + " cannot be read"}}, atBase)
			return out
		}
		var out audit.CIRead
		var unread []unreadFlow
		for _, e := range entries {
			file := path.Join(workflowsFolder, e.Name())
			if !isWorkflow(file) {
				continue
			}
			out.Files++
			run := workflowRun(words, repo, file, command)
			if run.Fault != "" && out.Fault == "" {
				out.Fault, out.File = whyShown(names, run.Fault, command), model.Shown(textSaid(names, copyPath(file)))
			}
			overLimit(&out, names, file, run.OverLimit)
			out.Held = out.Held || run.Held
			if run.Unread != "" {
				unread = append(unread, unreadFlow{file, run.Unread})
			}
		}
		sinceBase(&out, names, unread, atBase)
		return out
	}
}

// unreadFlow is a workflow gragas cannot read, or the folder of them, and why.
type unreadFlow struct{ file, why string }

// flowsAt is what the merge base has at the workflows' folder and below it. why
// is why there is none to ask, and failed that reading it failed.
type flowsAt struct {
	files       []string
	why, failed string
}

// workflowsAtBase reads the merge base of the project l once, when first asked.
func workflowsAtBase(ctx context.Context, l project.Loaded, ask ProjectAsk) func() flowsAt {
	return sync.OnceValue(func() flowsAt {
		h, base, why, failed := askBase(ctx, l, ask)
		switch {
		case failed != nil:
			return flowsAt{failed: failed.Error()}
		case why != "":
			return flowsAt{why: why}
		}
		files, err := h.Files(ctx, l.Root, base)
		if err != nil {
			return flowsAt{failed: err.Error()}
		}
		var out flowsAt
		for _, f := range files {
			if f.Path == workflowsFolder || strings.HasPrefix(f.Path, workflowsFolder+"/") {
				out.files = append(out.files, f.Path)
			}
		}
		return out
	})
}

// sinceBase says in out the first of unread, held to the merge base: one that is
// new there is no reason, and with no workflow at the merge base it counts for
// none.
func sinceBase(out *audit.CIRead, names *format.Names, unread []unreadFlow, atBase func() flowsAt) {
	if len(unread) == 0 {
		return
	}
	if out.Held || atBase == nil {
		out.Unread = whyShown(names, unread[0].why)
		return
	}
	was := atBase()
	if was.why != "" || was.failed != "" {
		out.Unread = whyShown(names, unread[0].why)
		out.Unasked, out.BaseErr = whyShown(names, was.why), whyShown(names, was.failed)
		return
	}
	hadOne := slices.ContainsFunc(was.files, isWorkflow)
	for _, u := range unread {
		switch {
		case slices.Contains(was.files, u.file):
			if out.Unread == "" {
				out.Unread = whyShown(names, u.why)
			}
			continue
		case out.New == "":
			out.New = whyShown(names, u.why+"; the merge base has no "+u.file+", so the command is asked of the other workflows")
		}
		if !hadOne {
			out.Files--
		}
	}
}

// overLimit keeps the first workflow past a YAML limit.
func overLimit(out *audit.CIRead, names *format.Names, file, why string) {
	if why != "" && out.OverLimit == "" {
		out.OverLimit, out.OverLimitFile = whyShown(names, why), model.Shown(textSaid(names, copyPath(file)))
	}
}

// pushHook is what the pre-push hook of repo runs, nil where its root has no
// package.json. One that is there and cannot be read is one.
func pushHook(repo fs.FS, names *format.Names) *audit.PushRead {
	if _, err := fs.Stat(repo, "package.json"); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	hook := project.ReadPushHook(func(file string) ([]byte, error) { return fs.ReadFile(repo, file) })
	out := audit.PushRead{Unread: whyShown(names, hook.Unread, hook.Line)}
	for _, c := range hook.Commands {
		out.Commands = append(out.Commands, audit.PushCommand{
			Text: c.Text, Why: whyShown(names, c.Why), Shown: commandShown(names, c.Text), Place: c.Place,
		})
	}
	return &out
}

// workflowRun is what the workflow file of repo says of command.
func workflowRun(words project.Words, repo fs.FS, file, command string) project.CIRun {
	data, err := fs.ReadFile(repo, file)
	if err != nil {
		return project.CIRun{Unread: file + " cannot be read"}
	}
	return words.ReadCIRun(file, data, command, ".")
}
