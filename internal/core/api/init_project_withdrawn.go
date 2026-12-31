package coreapi

// The withdrawn list as init's project form reads it (S39): the state file it
// writes holds what fetch would keep of it.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// asOfCachedList is how a warning says a cached list of no known date speaks.
const asOfCachedList = "as the cached list says, its date not known"

// withdrawnWarning is the warning over a pinned release the list withdraws,
// for check and for init over a pin that stays.
func withdrawnWarning(version, asOf string) string {
	return "warning: release " + version + " is withdrawn, " + asOf
}

// archivedRelease is the warning over a release that says its rulebook is
// archived, for check and for init.
func archivedRelease(rulebook string) string {
	return "warning: the rulebook " + rulebook + " is archived: it takes no further changes"
}

// archivedByList is the warning over a list that names an archive, whose
// successor and date are the unsigned list's word, shown and never followed.
func archivedByList(rulebook, asOf string, a model.StateArchive) string {
	return "warning: the rulebook " + rulebook + " is archived, " + asOf + ": it takes no further changes; the list names the successor " + release.Shown(a.Successor) + ", archived on " + a.Date
}

// initList is what init read of the withdrawn list: the state file as it was
// and as the read leaves it, nil where init is to keep none, and what a warning
// says.
type initList struct {
	held model.ProjectState
	next *model.ProjectState
	rows []string
}

// readingList is f with the withdrawn list of its source read, as fetch reads
// it. A list fetch refuses is refused here. The reason of a withdrawal is
// a text of a private rulebook (id), and init writes no pin that says private,
// so it is held. A release the list withdraws is
// refused where init chooses it, as upgrade refuses a target, and warned of
// where a pin names it already, as check warns. A list not read leaves a
// warning that says why. An archive, named by the release's identity (of) or
// by the list, is warned of in check's words.
//
// The plan's inputs are read before the state file is read here
// (projectInitInputs), and the write takes their digest: a check or a fetch that
// writes the file between the two reads makes that digest stale, so the plan is
// refused and what was written stays. A state file git tracks is not this
// machine's, so it holds the list to nothing, as in check. Where git cannot be
// asked, the file may be this machine's, and the list is held to it.
func (f ProjectInit) readingList(ctx context.Context, p port.Ports, root model.Root, id model.RulebookIdentity) (ProjectInit, error) {
	held, present, err := heldState(p.Tree, root, projectStatePath)
	if newer, ok := errors.AsType[*project.NewerFile](err); ok {
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("%s is format %d, and this gragas reads %s format %d", projectStatePath, newer.Found, newer.Name, newer.Reads),
			Hint:   fmt.Sprintf("install a gragas that reads %s format %d", newer.Name, newer.Found), Advice: true,
		}
	}
	if err != nil {
		return f, fetchSaid(p.Owned, f.NamesFile, err)
	}
	own := true
	if present {
		var tracked bool
		if tracked, own = f.ownState(ctx, root); tracked {
			held = model.ProjectState{}
		}
	}
	// the list's words are said by the names list, and kept as they are
	names, _, err := readBookNames(p.Owned, f.NamesFile)
	if err != nil {
		return f, err
	}
	book := memberSaid(names, f.Rulebook)
	today := p.Clock.Now().UTC().Format(time.DateOnly)
	ask := FetchAsk{State: projectStatePath, Today: func() string { return today }, NamesFile: f.NamesFile}
	over, there := held, present
	if f.list.next != nil {
		over, there = *f.list.next, true
	}
	w, kept, err := readList(ctx, p, ask, model.Fetch{Source: f.Source, Version: f.Version}, over, there)
	if r, ok := errors.AsType[withdrawnRefused](err); ok {
		return f, &apply.RefusedError{Reason: r.Msg, Hint: "ask the maintainer of " + book + " to mend " + release.WithdrawnPath, Advice: true}
	}
	if newer, ok := errors.AsType[*release.NotReady](err); ok {
		return f, &apply.NotReadyError{Reason: newer.Msg, Hint: "install a gragas that reads this list", Advice: true}
	}
	if err != nil {
		return f, err
	}
	f.list.held = held
	if kept.next != nil {
		f.list.next = kept.next
	}
	if !own {
		f.list.next = nil
	}
	asOf := "as the list read on " + today + " says"
	if w.Cached {
		asOf = asOfCachedList
		f.list.rows = append(f.list.rows, project.NotCheckedWithdrawn+": the source of "+book+" "+w.Unread)
	} else if w.NotChecked != "" {
		f.list.rows = append(f.list.rows, w.NotChecked)
	}
	switch {
	case id.Kind == model.KindArchived:
		f.list.rows = append(f.list.rows, archivedRelease(book))
	case kept.archived != nil:
		archive := *kept.archived
		archive.Successor = memberSaid(names, archive.Successor)
		f.list.rows = append(f.list.rows, archivedByList(book, asOf, archive))
	}
	switch {
	case w.Release == nil:
	case f.kept || f.moved != nil:
		f.list.rows = append(f.list.rows, withdrawnWarning(f.Version, asOf))
	default:
		if id.Private {
			w.Release.Reason = model.HeldText
		}
		return f, &apply.RefusedError{Reason: withdrawnTarget(f.Version, w.Release.Date, "given on the command", memberSaid(names, w.Release.Reason)), Hint: "name another release with --version", Advice: true}
	}
	return f, nil
}

// ownState is whether git tracks the state file at root, and whether the file is
// known to be this machine's own: one git tracks, or one git cannot be asked
// about, is not, and is never written, as check never writes it.
func (f ProjectInit) ownState(ctx context.Context, root model.Root) (tracked, own bool) {
	tracked, err := trackedAt(ctx, root, projectStatePath, f.OpenHistory)
	return tracked, notOwn(projectStatePath, tracked, err) == ""
}

// stateSaid is what the state file s holds, for a plan: whether tools were
// found, and the withdrawn list of source where one was read.
func stateSaid(s model.ProjectState, source string) string {
	says := "what gragas found of this machine's tools"
	if len(s.Tools) == 0 {
		says += ", none yet"
	}
	own := s.For(source)
	if own.LastFetch == "" {
		return says
	}
	kept := s.List(source)
	list := "none withdrawn"
	if len(kept.Releases) > 0 {
		list = "withdrawn " + strings.Join(kept.Releases, ", ")
	}
	if kept.Archived != nil {
		list += ", and the rulebook archived"
	}
	return says + "; the withdrawn list as read on " + own.LastFetch + ": " + list
}
