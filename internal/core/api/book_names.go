package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// NamesFound is the findings the names check made, in their order among
// Findings. They are told by the mark the check set and never by their
// words: a list that holds a word of them masks those words, and a caller
// that matched them would find none and call the rulebook clean.
func (r BookReport) NamesFound() []model.Finding {
	out := make([]model.Finding, 0, len(r.namesAt))
	for _, i := range r.namesAt {
		out = append(out, r.Findings[i])
	}
	return out
}

// checkerNames is the names check over what the load read of checkers/: the
// path of every file the listing holds, and every line of each declaration
// it read, since a declaration's words reach the report as the rulebook's do.
// No list finds nothing.
func checkerNames(names *format.Names, l format.Loaded, code link.CheckerCode) []format.Finding {
	if names == nil {
		return nil
	}
	data := map[string][]byte{}
	for _, f := range code.Files {
		data[f.Path] = f.Data
	}
	literals := format.Literals(l.Book.Terms)
	var out []format.Finding
	for _, rel := range code.Listing {
		out = append(out, format.NamesIn(names, literals, path.Join(l.Dir, rel), data[rel])...)
	}
	return out
}

// masked hides each login, with a list and with none, and each name of the list
// in every finding and notice of r, so that no line the report says holds one,
// whatever check made it: a path can hold either, and a schema's or a
// contract's words can quote a value that does. It masks as the repository audit
// does. Dir is left as it is: a caller reads files by it,
// and a name in it is a path finding on every file below it.
func masked(names *format.Names, r *BookReport) {
	say := loginsThen(names.Mask)
	for i, f := range r.Findings {
		r.Findings[i].Entity, r.Findings[i].File = say(f.Entity), say(copyPath(f.File))
		if slices.Contains(r.namesAt, i) {
			continue // a names finding's words are the check's own and hold no name
		}
		r.Findings[i].Msg, r.Findings[i].Fix = say(f.Msg), say(f.Fix)
	}
	for i, n := range r.Notices {
		r.Notices[i].Entity, r.Notices[i].File, r.Notices[i].Msg = say(n.Entity), say(copyPath(n.File)), say(n.Msg)
	}
}

// add puts f in r's findings, and its index among the names check's when that
// check made it.
func (r *BookReport) add(f format.Finding) {
	if f.Names {
		r.namesAt = append(r.namesAt, len(r.Findings))
	}
	file, line := placeOf(f)
	r.Findings = append(r.Findings, model.Finding{Entity: entityOf(f), Msg: f.Msg, Fix: f.Fix, File: file, Line: line})
}

// maskedError is an error said in other words than its own: a format error can
// quote a value or name a path that holds a listed name or a login, and a
// load's ending reaches the screen as its findings do. errors.Is and errors.As
// still see what it wraps.
type maskedError struct {
	err  error
	text string
}

func (e *maskedError) Error() string { return e.text }
func (e *maskedError) Unwrap() error { return e.err }

// maskErr is err as it may be said (textSaid), with a list and with none. An
// error whose words that does not change is handed back as it is.
func maskErr(names *format.Names, err error) error {
	if err == nil {
		return nil
	}
	if said, hid := saidHiding(names, err.Error()); hid {
		return &maskedError{err: err, text: said}
	}
	return err
}

// MaskRefusal is a rule command's error as it may be said: a store's refusal
// quotes rows' ids, so each login is hidden and each name of the list at
// namesFile. A list that cannot be read is the error instead, so nothing is
// said unmasked.
func MaskRefusal(owned port.Owned, namesFile string, err error) error {
	if err == nil {
		return nil
	}
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return unread
	}
	if refused, ok := errors.AsType[*model.RuleRefused](err); ok {
		msg, inMsg := saidHiding(names, refused.Msg)
		hint, inHint := saidHiding(names, refused.Hint)
		if _, inError := saidHiding(names, err.Error()); inMsg || inHint || inError {
			return &model.RuleRefused{Msg: msg, Hint: hint, NotReady: refused.NotReady}
		}
		return err
	}
	return maskErr(names, err)
}

// The three ways the names check is off, told apart by readBookNames's
// answer: no list named is no notice and no list (format says it); a list
// that is not there is namesMissing; a list with no name in it is
// namesEmpty. A caller ends on whichever it must.
const (
	namesMissing = "the names check did not run: the names file that GRAGAS_NAMES_FILE or the names-file key names does not exist"
	namesEmpty   = "the names check did not run: the names file that GRAGAS_NAMES_FILE or the names-file key names holds no name"
)

// MaskedStore is s with every refusal of a rulebook said as MaskRefusal says
// it. The CLI wraps the run's store in it once, so no command can print the
// rows a refusal quotes unmasked.
func MaskedStore(s port.Store, owned port.Owned, namesFile string) port.Store {
	return maskedStore{inner: s, owned: owned, namesFile: namesFile}
}

type maskedStore struct {
	inner     port.Store
	owned     port.Owned
	namesFile string
}

// Load is the store's Load, a refusal masked. A refused load has no rulebook.
func (m maskedStore) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	rb, err := m.inner.Load(ctx, tables, checks, definitions, files)
	if errors.Is(err, port.ErrRulebookRefused) {
		return nil, MaskRefusal(m.owned, m.namesFile, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return rb, nil
}

// readBookNames reads the names list through the Owned port: the path is
// named by the settings and lies outside every root, and the list is read only
// when this account or root owns it and no other account can write it, since
// an account that could write it could take names out and the scan would pass
// on what it no longer looks for. A list refused so ends the run not ready.
// The notice says why the check will not run when there is no list, or no name
// in it. Neither the notice nor the refusal names the path: both reach --json
// and SARIF, which leave the machine, and the path says where the private list
// lives.
func readBookNames(owned port.Owned, file string) (*format.Names, string, error) {
	if file == "" {
		return nil, "", nil
	}
	data, err := owned.ReadOwned(file)
	if err == nil {
		n, perr := format.ParseNames(data)
		if bad, ok := errors.AsType[*format.BadNames](perr); ok {
			return nil, "", fmt.Errorf("%w: %w", ErrNotReady, bad)
		}
		if perr == nil && n.Len() == 0 {
			return nil, namesEmpty, nil
		}
		if perr != nil {
			return n, "", fmt.Errorf("the names list could not be read: %w", perr)
		}
		return n, "", nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, namesMissing, nil
	}
	if errors.Is(err, port.ErrNotOwned) {
		return nil, "", fmt.Errorf("%w: %w", ErrNotReady, refusedFor(err))
	}
	return nil, "", namesFailure(err)
}
