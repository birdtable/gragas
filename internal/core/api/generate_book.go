package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/generate"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StaleGenerated is the generated files of the format-3 rulebook at root that
// are missing or differ from what its sources make: rules.json and ids.lock,
// in that order, each an Output, or none when both are what the sources make.
// An Output is Committed when the book's committed_generated names it, or
// when the book has no such list: ids.lock always is, and rules.json is a
// build output where the list leaves it out (gen --check holds only the
// committed ones; docs/format/identity.md).
// rules.json holds no standing, so the proof grid is not read. No bindings or
// coverage file is made: nothing reads one (docs/format/README.md).
//
// A folder with no rulebook is ErrNoBook. A book with findings is the
// FindingsError and nothing is generated from a book that does not load clean.
// Nothing is written.
func StaleGenerated(ctx context.Context, p port.Ports, root model.Root) ([]Output, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rep, err := LoadBook(ctx, p, root)
	if err != nil {
		return nil, err
	}
	if n := len(rep.Findings); n > 0 {
		return nil, &FindingsError{Count: n}
	}
	lockPath := path.Join(rep.Dir, "ids.lock")
	lock, err := readGenerated(p, root, lockPath)
	if err != nil {
		return nil, err
	}
	listed := rep.Book.Identity.CommittedGenerated
	// rules.json is a build output only where the list leaves it out and the
	// history says it is not tracked; with no readable history it is held.
	made := []Output{
		{Path: path.Join(rep.Dir, generate.RulesJSON), Data: generate.RulesJSONOf(rep.Book), Committed: !rulesJSONIsBuildOutput(ctx, p, root, rep.Dir, listed)},
		{Path: lockPath, Data: generate.IDsLock(rep.Book, lock), Committed: true},
	}
	var stale []Output
	for _, o := range made {
		have, err := readGenerated(p, root, o.Path)
		if err != nil {
			return nil, err
		}
		if have == nil || !bytes.Equal(have, o.Data) {
			stale = append(stale, o)
		}
	}
	return stale, nil
}

// readGenerated is the file at name, nil when there is none.
func readGenerated(p port.Ports, root model.Root, name string) ([]byte, error) {
	data, err := p.Tree.Read(root, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if data == nil {
		data = []byte{}
	}
	return data, nil
}
