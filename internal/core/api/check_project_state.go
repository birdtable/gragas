package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// stateRun is what the run knows of this machine: its date, YYYY-MM-DD, "" when
// it is not known, the tools it found, and the names list its rows are said
// under, nil for none.
type stateRun struct {
	today string
	tools []model.StateTool
	names *format.Names
}

// stateChecks adds to out what the project's state file says of this machine,
// and a warning finding when git tracks the file. For a project pinned to a
// release it holds the release to the withdrawn list (withdrawnChecks), which
// may fetch the list and write it back to the file, and answers the list it
// took, one for each entry of the pin, so the release step reads each one's
// archive. A row it adds names no
// tool, so the check still ends done.
func stateChecks(ctx context.Context, p port.Ports, l project.Loaded, run stateRun, ask ProjectAsk, out model.ProjectCheck) (model.ProjectCheck, []listRead) {
	taken := make([]listRead, len(l.Pin.Entries()))
	if ask.Files.State == "" {
		return out, taken
	}
	file := path.Join(l.Folder, ask.Files.State)
	data, err := p.Tree.Read(l.Root, file)
	present := !errors.Is(err, fs.ErrNotExist)
	var held model.ProjectState
	if present && err == nil {
		held, err = parseState(p.Owned, ask.NamesFile, file, data)
	}
	tracked, trackErr := false, error(nil)
	if present {
		tracked, trackErr = trackedAt(ctx, l.Root, file, ask.OpenHistory)
	}
	at := stateAt{file: file, held: held, present: present, notOwn: notOwn(file, tracked, trackErr), today: run.today, names: run.names}
	for i := range taken {
		v := l.Of(i)
		switch {
		case v.Pin.Version == "":
		case present && err != nil:
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: ofRulebook(l, i) + project.NotCheckedWithdrawn + ": " + err.Error()})
		default:
			found := model.ProjectCheck{}
			found, taken[i] = withdrawnChecks(ctx, p, v, &at, ask, found)
			out = addOfEntry(out, l, i, found)
		}
	}
	if why := notOwn(file, tracked, trackErr); why == "" {
		out = recordTools(p, l, file, run.tools, out)
	}
	if !present {
		return out, taken
	}
	switch {
	case trackErr != nil:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether git tracks " + file + " was not checked: " + trackErr.Error()})
	case tracked:
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, file, file, 0,
			"warning: git tracks this machine's state file", "run git rm --cached "+file+" and add it to .gitignore"))
	}
	return out, taken
}

// addOfEntry adds to out what found says of the pin's entry i, naming its
// rulebook where the pin has several.
func addOfEntry(out model.ProjectCheck, l project.Loaded, i int, found model.ProjectCheck) model.ProjectCheck {
	for _, f := range found.Findings {
		if len(l.Pin.More) > 0 {
			f.Entity, f.Msg = f.Entity+" of "+l.Of(i).Pin.Rulebook, ofRulebook(l, i)+f.Msg
		}
		out.Findings = append(out.Findings, f)
	}
	for _, r := range found.NotChecked {
		r.Msg = ofRulebook(l, i) + r.Msg
		out.NotChecked = append(out.NotChecked, r)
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
		if s, perr := rewrittenState(file, data); perr == nil {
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
// taken; and the run's date, YYYY-MM-DD, "" when it is not known. names is
// the names list a reason is said under, nil for none.
type stateAt struct {
	file    string
	held    model.ProjectState
	present bool
	notOwn  string
	today   string
	names   *format.Names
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

// listRead is the withdrawn list of the pin's source as the run took it: the
// releases it withdraws, the archive it names (nil when none), and how a
// finding says it speaks. taken is false when no list was taken, so neither
// the release nor the archive was checked against one.
type listRead struct {
	taken    bool
	releases []string
	archived *model.StateArchive
	asOf     string
}

// withdrawnChecks holds the release read to the withdrawn list, and the
// release the pin's file names where AtLock read the lock's in its place
// (l.Bumped), so a bumped pin drops no finding. A list this machine fetched
// recently enough (project.Stale) speaks as it is. Otherwise
// the list is read at the tip of the pin's source (release.ReadWithdrawn),
// held to the releases and the archive this machine's own file keeps: a list
// that drops one is refused, and a refused list or one that could not be read
// is a row that says why, with nothing written. A list read live makes today
// the file's last fetch; one read from the cache keeps the date of the last
// fetch that reached the source, and past ask.WithdrawnDays it does not speak,
// a row says so. A file that is this machine's own, with the date known, is
// made to hold the list (WriteState, which leaves a file that says the same
// untouched). A list that names the release is a warning finding. The list
// taken is answered too, so the release step reads the archive it names, with
// the successor masked, since a finding quotes it.
func withdrawnChecks(ctx context.Context, p port.Ports, l project.Loaded, s *stateAt, ask ProjectAsk, out model.ProjectCheck) (model.ProjectCheck, listRead) {
	version := l.Pin.Version
	// the list of the pin's own source: the file holds one for each rulebook
	own := s.held.For(l.Pin.Source)
	stale := project.Stale(s.file, own, s.present, s.today, ask.WithdrawnDays)
	kept := s.held.List(l.Pin.Source)
	got := listRead{taken: true, releases: kept.Releases, archived: kept.Archived, asOf: "as the list read on " + own.LastFetch + " says"}
	if s.notOwn != "" || stale != "" {
		var why string
		if got, why = readWithdrawn(ctx, p, l, s, stale, &out); why != "" {
			return notCheckedWithdrawn(out, why), listRead{}
		}
	}
	for _, v := range []string{version, l.Bumped} {
		if v != "" && slices.Contains(got.releases, v) {
			out.Findings = append(out.Findings, gateFinding(model.GateWithdrawn, "release "+v, s.file, 0,
				withdrawnWarning(v, got.asOf), "upgrade to a release the withdrawn list does not name"))
		}
	}
	if a := got.archived; a != nil {
		got.archived = &model.StateArchive{Successor: memberSaid(s.names, a.Successor), Date: a.Date}
	}
	return out, got
}

// readWithdrawn reads the list at the tip of the pin's source and, in a file
// that is this machine's own with the date known, records it, its archive
// with it. It answers the list, the archive and how a finding says they speak
// (as of the run's own day for a live read, the file's last fetch for a cached
// one, and for a cached one of a file that is not this machine's, "as the
// cached list says, its date not known"), or why the list could not be taken.
// A cached list past its limit adds the row (stale) to out, and so does one
// cached for a file that is not this machine's own, whose last fetch cannot
// vouch for it.
func readWithdrawn(ctx context.Context, p port.Ports, l project.Loaded, s *stateAt, stale string, out *model.ProjectCheck) (got listRead, why string) {
	day := s.held.For(l.Pin.Source).LastFetch
	var kept model.WithdrawnList
	if s.notOwn == "" {
		kept = s.held.List(l.Pin.Source)
	} else {
		day = ""
	}
	read, err := release.ReadWithdrawn(ctx, p.Medium, l.Pin.Source, kept)
	if err != nil {
		return listRead{}, whyNoList(err, s.names)
	}
	got = listRead{taken: true, releases: release.Releases(read.List), archived: release.StateArchive(read.List)}
	got.asOf = "as the list read on " + day + " says"
	switch {
	case !read.Cached && s.today != "":
		day = s.today
		got.asOf = "as the list read on " + day + " says"
	case !read.Cached:
		got.asOf = "as the list read on this run says"
	case s.notOwn != "":
		got.asOf = asOfCachedList
		*out = notCheckedWithdrawn(*out, "the source "+read.Unread+" and "+s.notOwn+", so the list is the cache's and its date is not known")
	case stale != "":
		*out = notCheckedWithdrawn(*out, stale)
	}
	if s.notOwn == "" && s.today != "" && day != "" {
		next := s.held.Read(l.Pin.Source, day, slices.Sorted(slices.Values(got.releases)), got.archived)
		if _, err := WriteState(p.Tree, p.Writer, l.Root, s.file, next); err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the withdrawn list was read but not recorded: " + err.Error()})
		} else {
			// the next rulebook's list is written beside this one
			s.held = next
		}
	}
	return got, ""
}

// whyNoList is why err, release.ReadWithdrawn's, left no withdrawn list. Under
// a names list a refusal is said with its words masked before they are quoted,
// and a list of a newer format by its two numbers. Any other reason is left
// out: its words came ready made, and a listed name joined to an escape in one
// of them is not found.
func whyNoList(err error, names *format.Names) string {
	const refused, unread = "the withdrawn list was refused: ", "the withdrawn list could not be read"
	r, ok := errors.AsType[*release.Refused](err)
	switch {
	case names == nil && ok:
		return refused + refusedSaid(r, loginsSaid).Msg
	case names == nil:
		return unread + ": " + memberSaid(nil, err.Error())
	case ok:
		if said, whole := r.Masked(memberSay(names)); whole {
			return refused + said
		}
	}
	// fixed words, which hold no name
	if errors.Is(err, port.ErrNotFetched) {
		return unread + ", and this machine has none"
	}
	if newer, is := errors.AsType[*release.NotReady](err); is {
		if said, whole := newer.NewerList(); whole {
			return unread + ": " + said
		}
	}
	return unread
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
	entries, err := indexFiles(ctx, h, root)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == file }), nil
}

// composedOver is whether the layers id names hold its base as it names it, as
// a release over a base writes them: a row of bases written by hand beside a
// base doesn't say the base's rules are in.
func composedOver(id model.RulebookIdentity) bool {
	return slices.ContainsFunc(id.Bases, func(b model.Base) bool {
		return b.Name == id.Base.Name && b.Version == id.Base.Version && b.Fingerprint == id.Base.Fingerprint
	})
}

// uncomposedBase is the row for a book on a base that is not composed into it,
// as a folder's is: a run judges the book's own rules and none of the base's.
// show masks the base's name.
func uncomposedBase(id model.RulebookIdentity, show func(string) string) []model.NotChecked {
	if id.Base == nil || composedOver(id) {
		return nil
	}
	name := "another one (its name is not shown)"
	if model.SecretFault(id.Base.Name) == "" {
		name = show(id.Base.Name)
	}
	return []model.NotChecked{{Msg: "the rules of the base " + name + " were not judged: this run reads the rulebook's own lines only"}}
}
