package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// stateChecks adds to out what the project's state file says of this machine:
// for a project pinned to a release, that the withdrawn list was not checked
// when the file is missing or its last fetch is too old, and a warning
// finding when git tracks the file. It fetches nothing and writes nothing. A
// row it adds names no tool, so the check still ends done.
func stateChecks(ctx context.Context, tree port.Tree, l project.Loaded, today string, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	if ask.Files.State == "" {
		return out
	}
	file := path.Join(l.Folder, ask.Files.State)
	data, err := tree.Read(l.Root, file)
	present := !errors.Is(err, fs.ErrNotExist)
	var held model.ProjectState
	if present && err == nil {
		held, err = project.ParseState(file, data)
	}
	if l.Pin.Version != "" {
		switch why := project.Stale(file, held, present, today, ask.WithdrawnDays); {
		case present && err != nil:
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + err.Error()})
		case why != "":
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + why})
		}
	}
	if !present {
		return out
	}
	tracked, err := trackedAt(ctx, l.Root, file, ask)
	switch {
	case err != nil:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether git tracks " + file + " was not checked: " + err.Error()})
	case tracked:
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, file, file, 0,
			"warning: git tracks this machine's state file", "run git rm --cached "+file+" and add it to .gitignore"))
	}
	return out
}

// trackedAt is whether the repository's index holds file.
func trackedAt(ctx context.Context, root model.Root, file string, ask ProjectAsk) (bool, error) {
	if ask.OpenHistory == nil {
		return false, errors.New("this build reads no git")
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return false, err
	}
	entries, err := h.Files(ctx, root, "")
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == file }), nil
}
