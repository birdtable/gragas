package coreapi

// The names list over what explain and tools in a project answer. The mask is
// laid on a copy when the answer is whole, so that it never decides which entry
// was asked, and the screen and --json say the same.

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectNames is the names list at file, nil where there is none or no name
// in it. One that cannot be read is ErrNotReady whatever the reason: what it
// might hide is then not known, so nothing of the project is said.
func projectNames(ctx context.Context, owned port.Owned, file string) (*format.Names, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	names, _, err := readBookNames(owned, file)
	if err != nil {
		return nil, &loadNotReady{err}
	}
	return names, nil
}

// listedAsk is what explain and tools in a project are asked with, and the names
// list they read first, nil for none.
type listedAsk struct {
	ProjectAsk
	names *format.Names
}

// maskedOut is the error explain, tools or status in a project ends on with each listed
// name hidden: what a refusal in it quotes before it is escaped, then the whole
// text, which names files too. Its sentence stands, so it is not maskedRefusal,
// which says an error of several by its members alone. What a reader takes from
// beneath it is masked too (saidUnder, saidBeneath).
func maskedOut(err error, names *format.Names) error {
	if names == nil {
		return err
	}
	quotes, _ := apart(err)
	for _, q := range quotes {
		q.Mask(names.Mask)
	}
	return saidBeneath(&saidUnder{error: maskErr(names, err), names: names}, names)
}

// saidUnder is a masked error under which a reader finds a parent's refusal and
// a newer file in masked words too. Everything else beneath is found as it is,
// so errors.Is still looks there.
type saidUnder struct {
	error
	names *format.Names
}

func (e *saidUnder) Unwrap() error { return e.error }

// As answers for the two types a command says by themselves.
func (e *saidUnder) As(target any) bool {
	say := memberSay(e.names)
	switch t := target.(type) {
	case **ParentError:
		found, ok := errors.AsType[*ParentError](e.error)
		if !ok {
			return false
		}
		out := *found
		out.Msg, out.Why, out.Next = say(out.Msg), say(out.Why), say(out.Next)
		out.Err = saidAgain(out.Err, func(text string) (string, bool) { return say(text), say(text) != text })
		*t = &out
	case **format.NotReady:
		found, ok := errors.AsType[*format.NotReady](e.error)
		if !ok {
			return false
		}
		out := *found
		out.File = say(out.File)
		*t = &out
	default:
		return false
	}
	return true
}

// maskedExplained is e with each listed name hidden in what was typed and in
// what the project, its files or a plugin can have written; with no list it is
// e. NoProject, each Reason and Except, and the project's own checks were
// masked where they were made, before they were escaped.
// What the rulebook says stays as it is: a rule, its statement, its reasoning,
// its pair's files, and the entries, the layers and the links it gives.
func maskedExplained(e model.ProjectExplained, names *format.Names) model.ProjectExplained {
	if names == nil {
		return e
	}
	e.Asked, e.Release = names.Mask(e.Asked), names.Mask(e.Release)
	e.Observations, e.NotRead = maskedObserved(e.Observations, names), slices.Clone(e.NotRead)
	for i := range e.NotRead {
		n := &e.NotRead[i]
		n.Tool, n.Why = names.Mask(n.Tool), names.Mask(n.Why)
	}
	if e.Says != nil {
		says := *e.Says
		says.NoPair = names.Mask(says.NoPair) // a failed read names the build's folder
		if says.Pair != nil {
			pair := *says.Pair
			pair.Installed = names.Mask(pair.Installed)
			says.Pair = &pair
		}
		e.Says = &says
	}
	return e
}

// maskedTools is t with its rows masked as maskedExplained masks them.
func maskedTools(t model.ProjectTools, names *format.Names) model.ProjectTools {
	if names == nil {
		return t
	}
	t.Release, t.Tools = names.Mask(t.Release), slices.Clone(t.Tools)
	for i := range t.Tools {
		row := &t.Tools[i]
		row.Tool, row.Unknown = names.Mask(row.Tool), names.Mask(row.Unknown)
		row.Files = maskedEach(row.Files, names)
		row.Observations = maskedObserved(row.Observations, names)
	}
	return t
}

// maskedObserved is a copy of all with the tool, the key and the sentence of
// each entry masked.
func maskedObserved(all []model.ObservedEntry, names *format.Names) []model.ObservedEntry {
	out := slices.Clone(all)
	for i := range out {
		o := &out[i]
		o.Tool, o.Key, o.Text = names.Mask(o.Tool), names.Mask(o.Key), names.Mask(o.Text)
	}
	return out
}
