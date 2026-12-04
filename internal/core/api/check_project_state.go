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
// and why, unless the last fetch read it recently, and a warning finding when
// git tracks the file, whose last fetch is then not taken as this machine's.
// It fetches nothing and writes nothing. A row it adds names no tool, so the
// check still ends done.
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
	var tracked bool
	var trackErr error
	if present {
		tracked, trackErr = trackedAt(ctx, l.Root, file, ask)
	}
	if l.Pin.Version != "" {
		why := withdrawnWhy(file, held, present, today, l.Pin.Version, ask.WithdrawnDays)
		switch {
		case present && err != nil:
			why = err.Error()
		case why == "" && tracked:
			why = "git tracks " + file + ", so its last fetch may be another machine's"
		case why == "" && trackErr != nil:
			why = "whether git tracks " + file + " is not known, so its last fetch may be another machine's"
		}
		if why != "" {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + why})
		}
	}
	switch {
	case trackErr != nil:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether git tracks " + file + " was not checked: " + trackErr.Error()})
	case tracked:
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, file, file, 0,
			"warning: git tracks this machine's state file", "run git rm --cached "+file+" and add it to .gitignore"))
	}
	return out
}

// withdrawnWhy is why the withdrawn list does not speak for the release
// version, "" when it does. A file that lists the release says so, however
// old, since check does not say why and fetch --apply does; then a file too
// old, or none, says so. A recent one that does not list the release speaks:
// fetch --apply read the list at the tip of the release's source that day,
// and held it to the releases the file kept.
func withdrawnWhy(file string, s model.ProjectState, present bool, today, version string, days int) string {
	if slices.Contains(s.Withdrawn, version) {
		return file + " lists release " + version + " as withdrawn, and check does not say why: run " + project.FetchLine
	}
	return project.Stale(file, s, present, today, days)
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
