package coreapi

// What gragas keeps on this machine, listed: each kind, its size, its oldest
// entry and the age at which it is cleared by default. The call reads through
// the Tree port, and reads the working folder's runs from the FileJournal,
// and writes nothing (cache clear follows with the file journal's Forget).
// Nothing it reads carries a project's name: the files are named by digests.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// CacheSchema is the schema number of CacheListing.
const CacheSchema = 1

// CacheKind is one kind to list, as the registry in the settings package
// declares it; the call is handed it, so it imports no settings.
type CacheKind struct {
	Name, Holds string
	// Dir is the folder the kind lives in, "" when the machine has none.
	Dir string
	// Names are the files of the kind, as glob patterns (internal/pathglob) relative to Dir.
	Names []string
	// Journal is whether the files are the file journal's, whose runs say how
	// old an entry is.
	Journal bool
	// Built is whether this build fills the kind.
	Built bool
	// Nested is whether a name matches the leading folders of a path, so a
	// file at any depth below a folder a name matches belongs to the kind:
	// the scratch kind names a folder a run made, and its files lie below it.
	Nested bool
	// AnyAge is whether a clear removes an entry of the kind whatever its age.
	AnyAge bool
}

// CacheAsk is what a listing is asked for: the kinds, and how long they are
// kept, as the keep setting says it and in seconds.
type CacheAsk struct {
	// Root is the folder the file journal's runs are read for: the working
	// folder's. "" holds no runs.
	Root        model.Root
	Kinds       []CacheKind
	Keep        string
	KeepSeconds int64
}

// The types below live in the model, so the kit can name them.
type (
	// CacheListing is the answer of a cache listing, as the model holds it.
	CacheListing = model.CacheListing
	// CacheKindRow is one kind of the cache, as the model holds it.
	CacheKindRow = model.CacheKindRow
)

// CacheList lists what the kinds hold. It fails only on a read that went
// wrong; a folder that is not there holds nothing.
func CacheList(ctx context.Context, ports port.Ports, ask CacheAsk) (CacheListing, error) {
	out := CacheListing{Schema: CacheSchema, Keep: ask.Keep, Kinds: make([]CacheKindRow, 0, len(ask.Kinds))}
	now := ports.Clock.Now().Unix()
	for _, k := range ask.Kinds {
		if err := ctx.Err(); err != nil {
			return CacheListing{}, err
		}
		row := CacheKindRow{Kind: k.Name, Holds: k.Holds, Built: k.Built, ClearedAfter: ask.Keep}
		if k.AnyAge {
			row.ClearedAfter = "0d"
		}
		if err := fill(ports, ask.Root, k, &row, now); err != nil {
			return CacheListing{}, fmt.Errorf("%s: %w", k.Name, err)
		}
		out.Kinds = append(out.Kinds, row)
	}
	return out, nil
}

// fill reads one kind into row.
func fill(ports port.Ports, runsOf model.Root, k CacheKind, row *CacheKindRow, now int64) error {
	tree := ports.Tree
	nothing := func(why string) {
		row.Oldest, row.Age, row.OldestNote = nil, nil, why
	}
	if k.Dir == "" {
		row.SizeNote = "gragas has no folder for this: neither its XDG variable nor HOME is set"
		nothing(row.SizeNote)
		return nil
	}
	root, err := tree.Open(k.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		zero := int64(0)
		row.Size = &zero
		if k.Built {
			nothing("nothing is kept")
		} else {
			nothing("this build keeps none: it is filled by a later release")
		}
		return nil
	}
	if err != nil {
		return err
	}
	// The file journal judges the state folder as every call of it does, so
	// its runs are asked first, before a file there is listed: a state
	// folder a clone carries ends the listing, matching port.ErrCarried, and
	// no planted journal is counted.
	var runs []model.FileRun
	if k.Journal && runsOf != "" {
		if runs, err = ports.FileJournal.Runs(runsOf); err != nil {
			return err
		}
	}
	entries, err := tree.List(root, "", model.Every)
	if err != nil {
		return err
	}
	var size int64
	for _, e := range entries {
		if e.Dir || !named(k, e.Path) {
			continue
		}
		row.Files++
		size += e.Size
	}
	row.Size = &size
	switch {
	case !k.Journal && row.Files == 0 && !k.Built:
		nothing("this build keeps none: it is filled by a later release")
	case !k.Journal && row.Files == 0:
		nothing("nothing is kept")
	case !k.Journal:
		nothing("this kind carries no record of when an entry was made")
	default:
		fillRuns(runs, row, now)
	}
	return nil
}

// named is whether name is a file of the kind: one of its patterns, or, for a
// nested kind, a path below a folder one matches. A name's part stops at a
// slash, so a nested name is matched on as many leading folders as the pattern
// has parts, and the files below the last of them come with it.
func named(k CacheKind, name string) bool {
	return slices.ContainsFunc(k.Names, func(p string) bool {
		if ok, err := pathglob.Matches(p, name); err == nil && ok {
			return true
		}
		if !k.Nested {
			return false
		}
		parts := strings.SplitN(name, "/", strings.Count(p, "/")+2)
		if len(parts) <= strings.Count(p, "/")+1 {
			return false // no file below a folder the name could match
		}
		ok, err := pathglob.Matches(p, strings.Join(parts[:len(parts)-1], "/"))
		return err == nil && ok
	})
}

// fillRuns says of runs, those of the root's file journal, how old the oldest
// ended run is, taken from when it began, and how many are open. The file
// journal answers for one root, the working folder's, so the row says what
// that root holds; a run another root holds is not counted.
func fillRuns(runs []model.FileRun, row *CacheKindRow, now int64) {
	open, ended, oldest := 0, 0, int64(0)
	for _, r := range runs {
		if r.Outcome == "" {
			open++
			continue
		}
		if ended == 0 || r.Began < oldest {
			oldest = r.Began
		}
		ended++
	}
	row.Open = &open
	if ended == 0 {
		row.OldestNote = "no run has closed"
		return
	}
	age := max(now-oldest, 0)
	row.Oldest, row.Age = &oldest, &age
}
