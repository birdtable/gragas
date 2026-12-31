package coreapi

// The one way in to the project's readers. A refusal of theirs quotes the
// file's words, so it is handed on with each name of the list hidden. The list
// is read only when there is an error.

import (
	"context"
	"errors"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// loadProject is project.Load, a refusal masked. It opens no pinned release:
// atLock does, which loadLocked calls for a reader that reads no other record.
func loadProject(p port.Ports, namesFile, start, pinFile string) (project.Loaded, error) {
	l, err := project.Load(p.Tree, p.FileNames, start, pinFile)
	return l, maskedRefusal(p.Owned, namesFile, err)
}

// loadLocked is loadProject, and for a pin of a release the lock beside it,
// read at which the project is (atLock), its copy looked for through rd.
func loadLocked(ctx context.Context, p port.Ports, rd port.Readers, namesFile, start, pinFile string) (project.Loaded, error) {
	l, err := loadProject(p, namesFile, start, pinFile)
	if err != nil || l.Pin.Version == "" {
		return l, err
	}
	records, err := projectRecords(p, namesFile, l, ProjectNames{Lock: project.LockPath})
	if err != nil {
		return project.Loaded{}, err
	}
	out, err := atLock(ctx, p, rd, namesFile, l, records.Lock)
	// the lock goes on with the pin it was read for: without it no copy is held
	out.Records = records
	return out, err
}

// loadPin is project.LoadPin, a refusal masked.
func loadPin(p port.Ports, namesFile, start, pinFile string) (project.Loaded, error) {
	l, err := project.LoadPin(p.Tree, p.FileNames, start, pinFile)
	return l, maskedRefusal(p.Owned, namesFile, err)
}

// projectRecords is project.ReadRecords, a refusal masked.
func projectRecords(p port.Ports, namesFile string, l project.Loaded, names ProjectNames) (project.Records, error) {
	records, err := project.ReadRecords(p.Tree, l, project.Names(names))
	return records, maskedRefusal(p.Owned, namesFile, err)
}

// parseRecord is project.ParseWeakerRecord, a refusal masked.
func parseRecord(owned port.Owned, namesFile, file string, data []byte) (project.WeakerRecord, error) {
	record, err := project.ParseWeakerRecord(file, data)
	return record, maskedRefusal(owned, namesFile, err)
}

// recordable says why the record could not hold rows: what a read of it would
// refuse.
func recordable(rows []model.BaselineRow) error {
	_, err := recordBytes("the counts", project.WeakerRecord{Findings: rows})
	return err
}

// entryUnread is atLock's error, and which entry of the pin it is of.
type entryUnread struct {
	at int
	error
}

func (e *entryUnread) Unwrap() error { return e.error }

// atLock is project.AtLock through rd with the lock's own check, a refusal
// masked, for each entry of the pin.
func atLock(ctx context.Context, p port.Ports, rd port.Readers, namesFile string, l project.Loaded, lock *model.LockRecord) (project.Loaded, error) {
	held := l
	held.Records.Lock = lock
	for i := range l.Pin.Entries() {
		view := held.Of(i)
		at, err := project.AtLock(ctx, p.Tree, rd, view, view.Records.Lock, heldToLock(p.Tree, view.Records.Lock))
		if err != nil {
			return project.Loaded{}, &entryUnread{at: i, error: maskedRefusal(p.Owned, namesFile, err)}
		}
		held = held.Holding(i, at)
	}
	held.Records = l.Records
	return held, nil
}

// scopeOf is project.ScopeOf, a refusal masked. A path outside the project is
// no refusal of a file, and its error is handed on as it is.
func scopeOf(p port.Ports, namesFile string, l project.Loaded, names project.Names, rel string) (project.Scope, error) {
	s, err := project.ScopeOf(p.Tree, l, names, rel)
	if !errors.Is(err, port.ErrOutside) {
		err = maskedRefusal(p.Owned, namesFile, err)
	}
	return s, err
}

// projectPackages is project.Packages, which reads each manifest, a refusal
// masked.
func projectPackages(p port.Ports, namesFile string, l project.Loaded, names project.Names, paths []string) ([]project.Package, error) {
	out, err := project.Packages(p.Tree, l, names, paths)
	return out, maskedRefusal(p.Owned, namesFile, err)
}

// fetchNames reads the names list before fetch does anything: one that cannot
// be read ends it, with nothing fetched and nothing written.
func fetchNames(owned port.Owned, namesFile string) error {
	names, _, err := readBookNames(owned, namesFile)
	return maskErr(names, err)
}

// fetchLock is the lock beside the pin around start, nil for a project with none
// and for a pin of a folder, which has none to read.
func fetchLock(p port.Ports, namesFile, start, pinFile string) (*model.LockRecord, int, error) {
	l, err := project.LoadPin(p.Tree, p.FileNames, start, pinFile)
	if err != nil || l.Pin.Version == "" {
		return nil, 1, maskedRefusal(p.Owned, namesFile, err)
	}
	rec, err := projectRecords(p, namesFile, l, ProjectNames{Lock: project.LockPath})
	return rec.Lock, len(l.Pin.Entries()), err
}

// fetchRun is project.Fetch or project.FetchPlan.
type fetchRun func(ctx context.Context, tree port.Tree, names port.FileNames, from project.FetchFrom, start, pinFile string) (model.Fetch, error)

// lockedFetch is run for each rulebook of the pin, held to the project's lock,
// a refusal masked: the first rulebook's answer, with the later ones in
// Further.
func lockedFetch(ctx context.Context, run fetchRun, p port.Ports, namesFile, start, pinFile string) (model.Fetch, error) {
	from := fetchFrom(p)
	lock, entries, err := fetchLock(p, namesFile, start, pinFile)
	if err != nil {
		return model.Fetch{}, err
	}
	from.Lock = lock
	got, err := run(ctx, p.Tree, p.FileNames, from, start, pinFile)
	for i := 1; i < entries && err == nil; i++ {
		from.Entry = i
		var next model.Fetch
		next, err = run(ctx, p.Tree, p.FileNames, from, start, pinFile)
		got.Further = append(got.Further, next)
	}
	return got, maskedRefusal(p.Owned, namesFile, err)
}

// plannedFetch is project.FetchPlan, a refusal masked.
func plannedFetch(ctx context.Context, p port.Ports, namesFile, start, pinFile string) (model.Fetch, error) {
	return lockedFetch(ctx, project.FetchPlan, p, namesFile, start, pinFile)
}

// fetchedProject is project.Fetch, a refusal masked.
func fetchedProject(ctx context.Context, p port.Ports, namesFile, start, pinFile string) (model.Fetch, error) {
	return lockedFetch(ctx, project.Fetch, p, namesFile, start, pinFile)
}

// projectPlace is project.Place, a refusal masked.
func projectPlace(p port.Ports, namesFile, start, pinFile string) (model.Root, string, error) {
	root, folder, err := project.Place(p.Tree, p.FileNames, start, pinFile)
	return root, folder, maskedRefusal(p.Owned, namesFile, err)
}

// parseState is project.ParseState, a refusal masked.
func parseState(owned port.Owned, namesFile, file string, data []byte) (model.ProjectState, error) {
	held, err := project.ParseState(file, data)
	return held, maskedRefusal(owned, namesFile, err)
}

// rewrittenState is a state file that is written whole again: one that is
// refused holds nothing, and only a newer format, which quotes no word of the
// file, is answered.
func rewrittenState(file string, data []byte) (model.ProjectState, error) {
	held, err := project.ParseState(file, data)
	if newer, ok := errors.AsType[*project.NewerFile](err); ok {
		return model.ProjectState{}, newer
	}
	if err != nil {
		return model.ProjectState{}, nil
	}
	return held, nil
}

// quoting is a refusal that says which words of its sentence it quotes.
type quoting interface {
	error
	Mask(mask func(string) string)
}

// apart are the refusals in err that quote apart, through every wrapper and
// join, and whether err also holds words that none of them says again.
func apart(err error) (quotes []quoting, ready bool) {
	// not errors.As, which stops at the first of a join
	switch e := any(err).(type) {
	case quoting:
		return []quoting{e}, false
	case interface{ Unwrap() []error }:
		for _, c := range e.Unwrap() {
			q, r := apart(c)
			quotes, ready = append(quotes, q...), ready || r
		}
		return quotes, ready
	case interface{ Unwrap() error }:
		if c := e.Unwrap(); c != nil {
			quotes, _ = apart(c)
		}
	}
	return quotes, true
}

// said is what err says once its refusals are masked. An error of several that
// quotes a refusal says its members and never its own text, which may hold
// their words made ready.
func said(err error, mask func(string) string) string {
	if e, ok := any(err).(quoting); ok {
		return e.Error()
	}
	// words that no refusal quotes are the error's own, an operation and a
	// path say, and go over the list as they stand
	if quotes, _ := apart(err); len(quotes) == 0 {
		text, _ := hideLogins(err.Error())
		return mask(text)
	}
	if e, ok := any(err).(interface{ Unwrap() []error }); ok {
		var texts []string
		for _, c := range e.Unwrap() {
			texts = append(texts, said(c, mask))
		}
		return strings.Join(texts, "\n")
	}
	return mask(err.Error())
}

// maskedRefusal is err with the names of the list at namesFile hidden. A
// refusal keeps its type and its sentence, and only what it quotes is masked,
// each word before it is escaped; an error that holds words of its own is
// masked whole besides. With a list that cannot be read every quoted word is
// hidden, and an error with words of its own gives way to that. A refusal or
// lines to type found beneath the error are made again in masked words, and with
// an unreadable list give way to the list's own error.
func maskedRefusal(owned port.Owned, namesFile string, err error) error {
	out := maskedWords(owned, namesFile, err)
	if _, refused := AsRefusal(out); !refused && model.StepsOf(out) == nil {
		return out
	}
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return unread
	}
	return saidBeneath(out, memberSay(names))
}

// maskedWords is err with its quoting refusals and its own words masked.
func maskedWords(owned port.Owned, namesFile string, err error) error {
	if err == nil {
		return nil
	}
	quotes, ready := apart(err)
	// a login does not hang on the list, so it is looked for before it
	if len(quotes) == 0 {
		if text, hid := hideLogins(err.Error()); hid {
			err = &maskedError{err: err, text: text}
		}
	}
	names, _, unread := readBookNames(owned, namesFile)
	mask := func(string) string { return format.MaskedName }
	switch {
	case unread != nil && ready:
		return unread
	case unread == nil && names == nil:
		if _, several := any(err).(interface{ Unwrap() []error }); !several {
			return err
		}
		// no list hides nothing, and a join's own words may hold a login
		mask = func(word string) string { return word }
	case unread == nil:
		mask = names.Mask
	}
	for _, q := range quotes {
		q.Mask(mask)
	}
	if _, several := any(err).(interface{ Unwrap() []error }); several {
		return &maskedError{err: err, text: said(err, mask)}
	}
	if ready {
		return maskErr(names, err)
	}
	return err
}
