package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// stateRun is what the run knows of this machine: its date, YYYY-MM-DD, "" when
// it is not known, and the tools it found.
type stateRun struct {
	today string
	tools []model.StateTool
}

// stateChecks adds to out what the project's state file says of this machine,
// and a warning finding when git tracks the file. For a project pinned to a
// release it holds the release to the withdrawn list (withdrawnChecks), which
// may fetch the list and write it back to the file. A row it adds names no
// tool, so the check still ends done.
func stateChecks(ctx context.Context, p port.Ports, l project.Loaded, run stateRun, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	if ask.Files.State == "" {
		return out
	}
	file := path.Join(l.Folder, ask.Files.State)
	data, err := p.Tree.Read(l.Root, file)
	present := !errors.Is(err, fs.ErrNotExist)
	var held model.ProjectState
	if present && err == nil {
		held, err = project.ParseState(file, data)
	}
	tracked, trackErr := false, error(nil)
	if present {
		tracked, trackErr = trackedAt(ctx, l.Root, file, ask.OpenHistory)
	}
	if l.Pin.Version != "" {
		if present && err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + err.Error()})
		} else {
			out = withdrawnChecks(ctx, p, l, stateAt{file, held, present, notOwn(file, tracked, trackErr), run.today}, ask, out)
		}
	}
	if why := notOwn(file, tracked, trackErr); why == "" {
		out = recordTools(p, l, file, run.tools, out)
	}
	if !present {
		return out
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

// recordTools makes the state file hold the tools this run found (project.Found),
// each with the version it reported, the step of the locate order that held it
// and whether the release was proven on it. The file is read again, since the
// withdrawn list may have just been written into it. WriteState leaves a file
// that already says the same untouched, so a run that found nothing new keeps its
// bytes and its time. A refusal is a row that names no tool.
func recordTools(p port.Ports, l project.Loaded, file string, tools []model.StateTool, out model.ProjectCheck) model.ProjectCheck {
	if len(tools) == 0 {
		return out
	}
	var held model.ProjectState
	if data, err := p.Tree.Read(l.Root, file); err == nil {
		// a file that does not parse is replaced whole, as WriteState does
		if s, perr := project.ParseState(file, data); perr == nil {
			held = s
		}
	}
	if _, err := WriteState(p.Tree, p.Writer, l.Root, file, project.Found(held, tools)); err != nil {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tools found were not recorded: " + err.Error()})
	}
	return out
}

// stateAt is the state file as the run found it: its path, what it holds,
// whether it is there, and why it is not this machine's own, "" when git does
// not track it (or it is not there), so its word on the withdrawn list is
// taken; and the run's date, YYYY-MM-DD, "" when it is not known.
type stateAt struct {
	file    string
	held    model.ProjectState
	present bool
	notOwn  string
	today   string
}

// notOwn is why the state file at file is not this machine's own: git tracks
// it, or whether it does is not known; "" when git does not.
func notOwn(file string, tracked bool, err error) string {
	switch {
	case err != nil:
		return "whether git tracks " + file + " is not known"
	case tracked:
		return "git tracks " + file
	}
	return ""
}

// withdrawnChecks holds the release read to the withdrawn list, and the
// release the pin's file names where AtLock read the lock's in its place
// (l.Bumped), so a bumped pin drops no finding. A list this machine fetched
// recently enough (project.Stale) speaks as it is. Otherwise
// the list is read at the tip of the pin's source (release.ReadWithdrawn),
// held to the releases this machine's own file keeps: a list that drops one is
// refused, and a refused list or one that could not be read is a row that says
// why, with nothing written. A list read live makes today the file's last
// fetch; one read from the cache keeps the date of the last fetch that reached
// the source, and past ask.WithdrawnDays it does not speak, a row says so. A
// file that is this machine's own, with the date known, is made to hold the
// list (WriteState, which leaves a file that says the same untouched). A list
// that names the release is a warning finding.
func withdrawnChecks(ctx context.Context, p port.Ports, l project.Loaded, s stateAt, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	version := l.Pin.Version
	// the list of the pin's own source: the file holds one for each rulebook
	own := s.held.For(l.Pin.Source)
	stale := project.Stale(s.file, own, s.present, s.today, ask.WithdrawnDays)
	list, asOf := s.held.Releases(l.Pin.Source), "as the list read on "+own.LastFetch+" says"
	if s.notOwn != "" || stale != "" {
		var why string
		if list, asOf, why = readWithdrawn(ctx, p, l, s, stale, &out); why != "" {
			return notCheckedWithdrawn(out, why)
		}
	}
	for _, v := range []string{version, l.Bumped} {
		if v != "" && slices.Contains(list, v) {
			out.Findings = append(out.Findings, gateFinding(model.GateWithdrawn, "release "+v, s.file, 0,
				"warning: release "+v+" is withdrawn, "+asOf, "upgrade to a release the withdrawn list does not name"))
		}
	}
	return out
}

// readWithdrawn reads the list at the tip of the pin's source and, in a file
// that is this machine's own with the date known, records it. It answers the
// list and how a finding says it speaks (as of the run's own day for a live
// read, the file's last fetch for a cached one, and for a cached one of a file
// that is not this machine's, "as the cached list says, its date not known"),
// or why the list could not be taken. A cached list past its limit adds the row
// (stale) to out, and so does one cached for a file that is not this machine's
// own, whose last fetch cannot vouch for it.
func readWithdrawn(ctx context.Context, p port.Ports, l project.Loaded, s stateAt, stale string, out *model.ProjectCheck) (list []string, asOf, why string) {
	day := s.held.For(l.Pin.Source).LastFetch
	var kept []string
	if s.notOwn == "" {
		kept = s.held.Releases(l.Pin.Source)
	} else {
		day = ""
	}
	read, err := release.ReadWithdrawn(ctx, p.Remote, l.Pin.Source, kept)
	if _, refused := errors.AsType[*release.Refused](err); refused {
		return nil, "", "the withdrawn list was refused: " + err.Error()
	}
	if err != nil {
		return nil, "", "the withdrawn list could not be read: " + err.Error()
	}
	list = release.Releases(read.List)
	asOf = "as the list read on " + day + " says"
	switch {
	case !read.Cached && s.today != "":
		day = s.today
		asOf = "as the list read on " + day + " says"
	case !read.Cached:
		asOf = "as the list read on this run says"
	case s.notOwn != "":
		asOf = "as the cached list says, its date not known"
		*out = notCheckedWithdrawn(*out, "the source could not be reached and "+s.notOwn+", so the list is the cache's and its date is not known")
	case stale != "":
		*out = notCheckedWithdrawn(*out, stale)
	}
	if s.notOwn == "" && s.today != "" && day != "" {
		next := s.held.Read(l.Pin.Source, day, slices.Sorted(slices.Values(list)))
		if _, err := WriteState(p.Tree, p.Writer, l.Root, s.file, next); err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the withdrawn list was read but not recorded: " + err.Error()})
		}
	}
	return list, asOf, ""
}

// notCheckedWithdrawn is out with the row that says the withdrawn list was
// not checked, and why.
func notCheckedWithdrawn(out model.ProjectCheck, why string) model.ProjectCheck {
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: project.NotCheckedWithdrawn + ": " + why})
	return out
}

// trackedAt is whether the repository's index holds file.
func trackedAt(ctx context.Context, root model.Root, file string, open func() (port.History, error)) (bool, error) {
	if open == nil {
		return false, errors.New("this build reads no git")
	}
	h, err := open()
	if err != nil {
		return false, err
	}
	entries, err := h.Files(ctx, root, "")
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == file }), nil
}
