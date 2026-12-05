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
		tracked, trackErr = trackedAt(ctx, l.Root, file, ask)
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

// withdrawnChecks holds the pinned release to the withdrawn list. A list this
// machine fetched recently enough (project.Stale) speaks as it is. Otherwise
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
	stale := project.Stale(s.file, s.held, s.present, s.today, ask.WithdrawnDays)
	list, asOf := s.held.Withdrawn, "as the list read on "+s.held.LastFetch+" says"
	if s.notOwn != "" || stale != "" {
		var why string
		if list, asOf, why = readWithdrawn(ctx, p, l, s, stale, &out); why != "" {
			return notCheckedWithdrawn(out, why)
		}
	}
	if slices.Contains(list, version) {
		out.Findings = append(out.Findings, gateFinding(model.GateWithdrawn, "release "+version, s.file, 0,
			"warning: release "+version+" is withdrawn, "+asOf, "upgrade to a release the withdrawn list does not name"))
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
	day := s.held.LastFetch
	var kept []string
	if s.notOwn == "" {
		kept = s.held.Withdrawn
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
	if s.notOwn == "" && s.today != "" {
		next := s.held
		next.LastFetch, next.Withdrawn = day, slices.Sorted(slices.Values(list))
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

// withdrawnWhy is why the withdrawn list does not speak for the release
// version, in a build that reads none. A file that lists the release is
// quoted, however old; then a file too old, or none, says so (stale); and a
// recent one says only that the build reads no list (status, which asks git
// nothing and fetches nothing).
func withdrawnWhy(s stateAt, stale, version string) string {
	switch {
	case slices.Contains(s.held.Withdrawn, version):
		return s.file + " lists release " + version + " as withdrawn, and this build does not confirm the list"
	case stale != "":
		return stale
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
