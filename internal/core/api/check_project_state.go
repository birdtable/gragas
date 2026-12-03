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
// for a project pinned to a release, that the withdrawn list was not checked,
// and why, and a warning finding when git tracks the file. It fetches nothing
// and writes nothing. A row it adds names no tool, so the check still ends
// done.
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
		if present && err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + err.Error()})
		} else {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + withdrawnWhy(file, held, present, today, l.Pin.Version, ask.WithdrawnDays)})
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

// withdrawnWhy is why the withdrawn list does not speak for the release
// version. A file that lists the release is quoted, however old; then a file
// too old, or none, says so; and a recent one says that its list is not read,
// since nothing in this build fetches or vouches for it: a state file can be
// committed, so its word that nothing is withdrawn is not taken.
func withdrawnWhy(file string, s model.ProjectState, present bool, today, version string, days int) string {
	if slices.Contains(s.Withdrawn, version) {
		return file + " lists release " + version + " as withdrawn, and this build does not confirm the list"
	}
	if why := project.Stale(file, s, present, today, days); why != "" {
		return why
	}
	return "this build does not read the withdrawn list yet"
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
