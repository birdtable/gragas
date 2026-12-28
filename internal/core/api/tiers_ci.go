package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// workflowsFolder is where a repository's GitHub Actions workflows are.
const workflowsFolder = ".github/workflows"

// ciRuns answers what the workflows of repo say of a command: that one holds
// it, else the first reason none does, as a row or a finding may say it.
func ciRuns(words project.Words, repo fs.FS, names *format.Names) func(command string) audit.CIRead {
	return func(command string) audit.CIRead {
		entries, err := fs.ReadDir(repo, workflowsFolder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return audit.CIRead{Files: 1, Unread: workflowsFolder + " cannot be read"}
		}
		var out audit.CIRead
		for _, e := range entries {
			if !slices.Contains([]string{".yml", ".yaml"}, path.Ext(e.Name())) {
				continue
			}
			out.Files++
			file := path.Join(workflowsFolder, e.Name())
			run := workflowRun(words, repo, file, command)
			if run.Fault != "" && out.Fault == "" {
				out.Fault, out.File = whyShown(names, run.Fault, command), model.Shown(textSaid(names, copyPath(file)))
			}
			overLimit(&out, names, file, run.OverLimit)
			out.Held = out.Held || run.Held
			if run.Unread != "" && out.Unread == "" {
				out.Unread = whyShown(names, run.Unread)
			}
		}
		return out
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
