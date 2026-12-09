package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FetchParentLine is the line that fetches the parent a rulebook pins: the
// rulebook form of fetch, run with --apply.
const FetchParentLine = "gragas fetch --apply"

// FetchParentPlan is fetch's rulebook form without --apply: what --apply
// would do for the release the rulebook at root pins as its parent, read
// through readPinned from the releases cache alone, so nothing is fetched
// and nothing is written. A rulebook with no parent is FetchNone; a release
// the cache does not hold is FetchMissing; a copy held to the pin is
// FetchHeld; a copy the release's check refuses is FetchChanged, naming
// what was seen in Why, since --apply removes it and fetches it again. A pin
// whose own content hash is empty or in no form, which readPinned refuses
// before the cache, ends refused in --apply's words, so the plan never says
// it would fetch what --apply refuses; a copy outside the releases cache,
// which --apply never removes, ends refused too.
func FetchParentPlan(ctx context.Context, p port.Ports, root model.Root, rs Releases) (model.Fetch, error) {
	rs.Fetch, rs.Again = false, FetchParentLine
	pin, out, err := parentToFetch(ctx, p, root)
	if err != nil || out.State == model.FetchNone {
		return out, err
	}
	_, err = readPinned(ctx, p, rs, pin)
	switch r, refused := errors.AsType[*release.Refused](err); {
	case err == nil:
		out.State = model.FetchHeld
	case errors.Is(err, port.ErrNotFetched):
		out.State = model.FetchMissing
	case refused && r.Cause != release.HashEmpty && r.Cause != release.HashForm && r.Cause != release.Outside:
		out.State, out.Why = model.FetchChanged, fmt.Sprintf("refused (%s): %s", r.Cause, r.Msg)
	default:
		return model.Fetch{}, fetchRefusal(err, pin)
	}
	return out, nil
}

// FetchParent is fetch's rulebook form with --apply: the release the
// rulebook at root pins as its parent, fetched and held to the pin's content
// hash and its digest list through readPinned, the one path every command
// reads a pinned release by, into the releases cache. A copy already held to
// the pin is FetchHeld and nothing is fetched; a release fetched by this run
// is FetchPlaced. A release refused is a refusal naming the pin to mend, and
// nothing of it is kept.
//
// With ask.State set, the parent's withdrawn list is then read at the tip of
// its source and kept in the rulebook's state file, ask.State relative to
// root, as a project's fetch keeps it (keepWithdrawn): written only when a
// row differs, the day made the last fetch only by a list read live, and a
// list that drops a release the file keeps refused with nothing written.
// A parent held is read the same way, so a run that placed the parent but
// could not write the file leaves the next to record it. A list not reached
// is out.Withdrawn.NotChecked, and the file is not written.
func FetchParent(ctx context.Context, p port.Ports, root model.Root, rs Releases, ask FetchAsk) (model.Fetch, error) {
	rs.Fetch, rs.Again = true, FetchParentLine
	pin, out, err := parentToFetch(ctx, p, root)
	if err != nil || out.State == model.FetchNone {
		return out, err
	}
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return model.Fetch{}, fetchRefusal(err, pin)
	}
	out.State = model.FetchHeld
	if got.fresh {
		out.State = model.FetchPlaced
	}
	if ask.State == "" {
		return out, nil
	}
	if ask.State != "" {
		return out, keepDay(p, root, ask)
	}
	w, err := keepWithdrawn(ctx, p, root, ask.State, ask, out)
	out.Withdrawn = w
	return out, err
}

// parentToFetch is the parent pin of the rulebook at root and the fetch
// that names it, FetchNone for a rulebook that extends none. A rulebook.yaml
// that cannot be read, so whether it pins a parent is not known, is not
// ready, and gragas validate lists why.
func parentToFetch(ctx context.Context, p port.Ports, root model.Root) (pinned, model.Fetch, error) {
	rep, err := LoadBook(ctx, p, root)
	if err != nil {
		return pinned{}, model.Fetch{}, err
	}
	out := model.Fetch{Schema: model.FetchSchema, Pin: path.Join(rep.Dir, format.IdentityFile), Parent: true}
	pin, ok := parentPin(rep.Book)
	if !ok {
		if unreadIdentity(rep) {
			return pinned{}, model.Fetch{}, &ParentError{Next: "gragas validate",
				Msg: out.Pin + " has findings, so the parent it pins cannot be read"}
		}
		out.State = model.FetchNone
		return pin, out, nil
	}
	out.Rulebook, out.Version, out.Source, out.ContentHash = pin.rulebook, pin.version, pin.source, pin.hash
	if out.Source == "" {
		out.Source = pin.rulebook
	}
	return pin, out, nil
}

// unreadIdentity says rulebook.yaml has a finding, so the identity read is
// the zero value and says nothing of a parent.
func unreadIdentity(rep BookReport) bool {
	file := path.Join(rep.Dir, format.IdentityFile)
	for _, f := range rep.Findings {
		if f.File == file {
			return true
		}
	}
	return false
}

// fetchRefusal is err as fetch's rulebook form ends on it: a release
// refused is a refusal naming the pin to mend and the line to run then; any
// other error is itself.
func fetchRefusal(err error, pin pinned) error {
	if !RefusedRelease(err) {
		return err
	}
	return &parentRefused{msg: err.Error(),
		hint: "hold " + pin.field + " to the content hash the " + pin.role + "'s maintainer gives for " + pin.name() + ", then run " + FetchParentLine}
}

// parentRefused is a parent's release refused by fetch's rulebook form: what
// was seen, and the pin to mend. It ends refused.
type parentRefused struct{ msg, hint string }

func (e *parentRefused) Error() string { return e.msg }

// Word is the closing word a refused release ends on.
func (e *parentRefused) Word() model.Word { return model.Refused }

// Observed is what was seen.
func (e *parentRefused) Observed() string { return e.msg }

// Hint is the pin to mend and the line to run then.
func (e *parentRefused) Hint() string { return e.hint }

// keepDay is the rejected form: the day with no list read.
func keepDay(p port.Ports, root model.Root, ask FetchAsk) error {
	held, _, err := heldState(p.Tree, root, ask.State)
	if err != nil {
		return err
	}
	held.LastFetch = ask.Today()
	_, err = WriteState(p.Tree, p.Writer, root, ask.State, held)
	return err
}
