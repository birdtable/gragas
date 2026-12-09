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
	root, folder, err := project.Place(p.Tree, p.FileNames, start, pinFile)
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
		return nil, err
	}
	// the list of this rulebook alone: a file that is also another's holds
	// one list for each source, and neither speaks for the other
	own := held.For(got.Source)
	w := &model.FetchWithdrawn{LastFetch: own.LastFetch}
	read, err := release.ReadWithdrawn(ctx, p.Remote, got.Source, held.List(got.Source))
	if r, ok := errors.AsType[*release.Refused](err); ok {
		return w, withdrawnRefused{r}
	}
	if errors.Is(err, port.ErrNotFetched) {
		w.NotChecked = project.NotCheckedWithdrawn + ": " + err.Error()
		return w, nil
	}
	if err != nil {
		return w, fmt.Errorf("read the withdrawn list: %w", err)
	}
	w.Commit, w.Cached = read.Commit, read.Cached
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
		if why := project.Stale(file, own, present, today, ask.WithdrawnDays); why != "" {
			w.NotChecked = project.NotCheckedWithdrawn + ": " + why
		}
	} else {
		day, w.LastFetch = today, today
	}
	if day == "" {
		// a list with no day to say it was read on is not kept
		return w, nil
	}
	next := held.Read(got.Source, day, release.Releases(read.List), release.StateArchive(read.List))
	if _, err := WriteState(p.Tree, p.Writer, root, file, next); err != nil {
		return w, projectNotReady(err)
	}
	return w, nil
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
	held, err := project.ParseState(file, data)
	if _, newer := errors.AsType[*project.NewerFile](err); newer {
		return model.ProjectState{}, true, projectNotReady(err)
	}
	if err != nil {
		return model.ProjectState{}, true, nil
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
