package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// withdrawnAt reads the withdrawn list of the release got fetched, at the
// tip of its source (release.ReadWithdrawn), sets got.Withdrawn and keeps
// what the list withdraws, and the archive it names, in the project's state
// file, so the next read is held to it: a list that drops a release or the
// archive the file keeps is refused. A list
// read live makes today the state file's last fetch; one read from the cache
// keeps the date of the last fetch that reached the source, and past
// ask.WithdrawnDays it does not speak for this machine. A source never
// reached, with no tip kept, is not checked, and the file is not written.
// A refused list ends refused and writes nothing.
func withdrawnAt(ctx context.Context, p port.Ports, start, pinFile string, ask FetchAsk, got model.Fetch) (model.Fetch, error) {
	root, folder, err := projectPlace(p, ask.NamesFile, start, pinFile)
	if err != nil {
		return got, projectNotReady(err)
	}
	w, err := keepWithdrawn(ctx, p, root, path.Join(folder, ask.State), ask, got)
	got.Withdrawn = w
	return got, err
}

// keepWithdrawn is withdrawnAt for the state file at file in root, the
// release got, of the rulebook at its Source: the list read, and what it
// withdraws kept in the file. The project's fetch and a rulebook's parent
// fetch both read the list by it, so neither stamps a last fetch the other
// way.
func keepWithdrawn(ctx context.Context, p port.Ports, root model.Root, file string, ask FetchAsk, got model.Fetch) (*model.FetchWithdrawn, error) {
	held, present, err := heldState(p.Tree, root, file)
	if err != nil {
		return nil, fetchSaid(p.Owned, ask.NamesFile, err)
	}
	ask.State = file
	w, kept, err := readList(ctx, p, ask, got, held, present)
	if err != nil || kept.next == nil {
		return w, err
	}
	if _, err := WriteState(p.Tree, p.Writer, root, file, *kept.next); err != nil {
		return w, fetchSaid(p.Owned, ask.NamesFile, projectNotReady(err))
	}
	return w, nil
}

// readList is keepWithdrawn's read, over the state file at ask.State in its
// root as held holds it, which writes nothing: what the list says of the
// release got, and what it leaves to keep. Fetch and init read the list by
// it.
func readList(ctx context.Context, p port.Ports, ask FetchAsk, got model.Fetch, held model.ProjectState, present bool) (*model.FetchWithdrawn, keptList, error) {
	// the list of this rulebook alone: a file that is also another's holds
	// one list for each source, and neither speaks for the other
	own := held.For(got.Source)
	w := &model.FetchWithdrawn{LastFetch: own.LastFetch}
	read, err := release.ReadWithdrawn(ctx, p.Medium, got.Source, held.List(got.Source))
	if r, ok := errors.AsType[*release.Refused](err); ok {
		return w, keptList{}, fetchSaid(p.Owned, ask.NamesFile, withdrawnRefused{r})
	}
	if errors.Is(err, port.ErrNotFetched) {
		w.NotChecked = notCheckedSaid(p.Owned, ask.NamesFile, err.Error())
		return w, keptList{}, nil
	}
	if err != nil {
		return w, keptList{}, fetchSaid(p.Owned, ask.NamesFile, fmt.Errorf("read the withdrawn list: %w", err))
	}
	kept := keptList{archived: release.StateArchive(read.List)}
	w.Commit, w.Cached, w.Unread, w.Archived = read.Commit, read.Cached, read.Unread, release.StateArchive(read.List)
	if e, ok := release.Listed(read.List, got.Version); ok {
		w.Release = &model.FetchWithdrawal{Reason: e.Reason, Date: e.Date}
	}
	today := ""
	if ask.Today != nil {
		today = ask.Today()
	}
	day := own.LastFetch
	if read.Cached {
		w.Days = daysSince(own.LastFetch, today)
		if why := project.Stale(ask.State, own, present, today, ask.WithdrawnDays); why != "" {
			w.NotChecked = notCheckedSaid(p.Owned, ask.NamesFile, why)
		}
	} else {
		day, w.LastFetch = today, today
	}
	if day == "" {
		// a list with no day to say it was read on is not kept
		return w, kept, nil
	}
	next := held.Read(got.Source, day, release.Releases(read.List), kept.archived)
	kept.next = &next
	return w, kept, nil
}

// keptList is what a read of the withdrawn list leaves to keep: the state
// file as the read leaves it, nil where it keeps none, and the archive the
// list names, nil when none.
type keptList struct {
	next     *model.ProjectState
	archived *model.StateArchive
}

// heldState is the state file at file as it is, and whether it is there. A
// file that does not parse holds nothing, since the fetch writes it whole
// again; one in a newer format is not ready, and is never written over.
func heldState(tree port.Tree, root model.Root, file string) (model.ProjectState, bool, error) {
	data, err := tree.Read(root, file)
	if errors.Is(err, fs.ErrNotExist) {
		return model.ProjectState{}, false, nil
	}
	if err != nil {
		return model.ProjectState{}, true, fmt.Errorf("read %s: %w", file, err)
	}
	held, err := rewrittenState(file, data)
	if err != nil {
		return model.ProjectState{}, true, projectNotReady(err)
	}
	return held, true, nil
}

// daysSince is how many whole days lie from then to today, both YYYY-MM-DD;
// 0 when either is no date.
func daysSince(then, today string) int {
	a, err := time.Parse(time.DateOnly, then)
	if err != nil {
		return 0
	}
	b, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

// withdrawnRefused is a withdrawn list refused, as a refusal: what was seen,
// and fetch again as the line to type once the list is mended.
type withdrawnRefused struct{ *release.Refused }

func (e withdrawnRefused) Observed() string { return e.Msg }

func (withdrawnRefused) Hint() string { return project.FetchLine }
