package coreapi

// The withdrawn list as init's project form reads it (S39): the state file it
// writes holds what fetch would keep of it.

import (
	"context"
	"errors"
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

// initList is what init read of the withdrawn list: the state file as the read
// leaves it, nil where it keeps none, and what a warning says.
type initList struct {
	next *model.ProjectState
	rows []string
}

// readingList is f with the withdrawn list of its source read, as fetch reads
// it. A list fetch refuses is refused here. A release the list withdraws is
// refused where init chooses it, as upgrade refuses a target, and warned of
// where a pin names it already, as check warns. A list not read leaves a
// warning that says why. An archive, named by the release's identity (of) or
// by the list, is warned of in check's words.
func (f ProjectInit) readingList(ctx context.Context, p port.Ports, root model.Root, of model.IdentityKind) (ProjectInit, error) {
	held, present, err := heldState(p.Tree, root, projectStatePath)
	if err != nil {
		return f, fetchSaid(p.Owned, f.NamesFile, err)
	}
	// the list's words are said by the names list, and kept as they are
	names, _, err := readBookNames(p.Owned, f.NamesFile)
	if err != nil {
		return f, err
	}
	book := memberSaid(names, f.Rulebook)
	today := p.Clock.Now().UTC().Format(time.DateOnly)
	ask := FetchAsk{State: projectStatePath, Today: func() string { return today }, NamesFile: f.NamesFile}
	w, kept, err := readList(ctx, p, ask, model.Fetch{Source: f.Source, Version: f.Version}, held, present)
	if r, ok := errors.AsType[withdrawnRefused](err); ok {
		return f, &apply.RefusedError{Reason: r.Msg, Hint: "ask the maintainer of " + book + " to mend " + release.WithdrawnPath, Advice: true}
	}
	if newer, ok := errors.AsType[*release.NotReady](err); ok {
		return f, &apply.NotReadyError{Reason: newer.Msg, Hint: "install a gragas that reads this list", Advice: true}
	}
	if err != nil {
		return f, err
	}
	f.list.next = kept.next
	asOf := "as the list read on " + today + " says"
	if w.Cached {
		asOf = asOfCachedList
		f.list.rows = append(f.list.rows, project.NotCheckedWithdrawn+": the source of "+book+" could not be reached")
	} else if w.NotChecked != "" {
		f.list.rows = append(f.list.rows, w.NotChecked)
	}
	switch {
	case of == model.KindArchived:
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
		return f, &apply.RefusedError{Reason: withdrawnTarget(f.Version, w.Release.Date, "given on the command", memberSaid(names, w.Release.Reason)), Hint: "name another release with --version", Advice: true}
	}
	return f, nil
}

// stateHolds is what the state file init writes will hold.
func (f ProjectInit) stateHolds() string {
	says := "what gragas found of this machine's tools, none yet"
	if f.list.next == nil {
		return says
	}
	own := f.list.next.For(f.Source)
	kept := f.list.next.List(f.Source)
	list := "none withdrawn"
	if len(kept.Releases) > 0 {
		list = "withdrawn " + strings.Join(kept.Releases, ", ")
	}
	if kept.Archived != nil {
		list += ", and the rulebook archived"
	}
	return says + "; the withdrawn list as read on " + own.LastFetch + ": " + list
}
