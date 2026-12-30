package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A file a step names in full inside the config's folder is mirrored only where
// git tracks it, and the plugin then speaks of a file that is not there for it.
// Where the plugin refuses over such a read, the host's words stand in its
// place. A read that succeeds is left as it was: the name may be of a file the
// tool can do without.

// notGivenError is a file a read was not given, and why.
type notGivenError struct{ file, of, why string }

func (e *notGivenError) Error() string {
	return fmt.Sprintf("the file %s is not given to a read of %s: %s: %v", e.file, e.of, e.why, port.ErrRefused)
}

func (e *notGivenError) Unwrap() error { return port.ErrRefused }

// notGiven is the error of the file at p, kept from this read for why.
func (c closing) notGiven(p, why string) error {
	of := "the config at the project's root"
	if c.dir != "" {
		of = "the config in " + c.dir
	}
	return &notGivenError{file: p, of: of, why: why}
}

// lookUntracked keeps the file glob names in full where it stands and git does
// not track it. A package's files are not the project's to add. It only looks
// for better words: where the look fails, none are kept and the read goes on.
func (c closing) lookUntracked(glob string, entries []model.Entry) {
	if c.untracked == nil || strings.ContainsAny(glob, "*?[{") {
		return
	}
	p := strings.TrimPrefix(glob, "./")
	if c.above == nil {
		p = path.Join(c.dir, p)
	}
	if slices.Contains(strings.Split(p, "/"), "node_modules") {
		return
	}
	stands, why, err := c.standing(p, entries)
	if err == nil && !stands && why == untrackedWhy && *c.untracked == nil {
		*c.untracked = c.notGiven(p, why)
	}
}

// untrackedOver is err with the file the read was not given in the place of the
// plugin's refusal.
func untrackedOver(ctx context.Context, err, untracked error) error {
	if ctx.Err() == nil && untracked != nil && errors.Is(err, plugins.ErrRefused) {
		return untracked
	}
	return err
}

// untrackedIn is the file, as one word of a command line, that err says git
// does not track, "" where err says another thing.
func untrackedIn(err error) string {
	if e, ok := errors.AsType[*notGivenError](err); ok && e.why == untrackedWhy {
		return shellWord(e.file)
	}
	return ""
}
