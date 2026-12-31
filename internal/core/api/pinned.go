package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinned is one release a rulebook pins: its parent or one import.
type pinned struct {
	// role is "parent" or "import", as a message names it.
	role string
	// rulebook and version are the pin; source and hash are where the
	// release is fetched from and the content hash it must have.
	rulebook, version, source, hash string
	// field is where the hash was read, as a person finds it.
	field string
	// commit is the commit the lock holds the tag at, "" where no lock
	// holds this release. It decides nothing: a tag that names another
	// commit now is a warning (pinnedRelease.moved).
	commit string
	// through is the medium the release is looked for in, set where the command
	// may take the project's installed package for it (ProjectAsk.readers). Nil
	// is looked for as a fetched copy alone.
	through port.Medium
	// sum is the walk this run already made of the release's copy, the zero
	// value for none (release.Want.Sum).
	sum model.TreeSum
	// say is Releases.Say, carried so that every message of this pin's release
	// hides what the names list holds before it cuts a word.
	say func(word string) string
	// engine is the build the release's engine minimum is held to, nil where
	// the release is not one a person asks to follow now.
	engine *string
	// copyAlone asks for the release's copy and nothing more: it is held as any
	// other, none of its tables is read, and the answer holds no content.
	copyAlone bool
	// sayHash asks a pin with no hash to be fetched and refused with the one
	// its release has (readSaid).
	sayHash bool
	// marked says the project the release is read for has private in its pin.
	// Left out it is false, and a private rulebook's texts are held back.
	marked bool
}

// engineHolds is *olderEngine for a release, listed as l or ended on err, that
// asks for a newer gragas than the build p holds it to. It is asked before
// anything else of the release is read, since such a release may hold what this
// build does not know.
func (p pinned) engineHolds(l release.List, err error) error {
	if p.engine == nil {
		return nil
	}
	asks := l.MinEngine
	if newer, ok := errors.AsType[*release.NotReady](err); ok {
		asks = newer.MinEngine
	}
	_, older := engineReady(asks, *p.engine, asIs)
	return older
}

// engineLines is the plan's line for a release whose engine minimum the build
// engine could not be held to, none where it was.
func engineLines(got release.Fetched, engine string, say func(string) string) []string {
	row, err := engineReady(got.List.MinEngine, engine, say)
	if err != nil || row == "" {
		return nil
	}
	return []string{row}
}

func (p pinned) name() string { return p.rulebook + " " + p.version }

// want is the release the pin names, fetched from its source, or from the
// rulebook's name when it names none.
func (p pinned) want() release.Want {
	source := p.source
	if source == "" {
		source = p.rulebook
	}
	name := p.rulebook
	if p.role == "previous release" {
		name = "" // the rulebook's own name is not known to the pin
	}
	return release.Want{Source: source, Version: p.version, ContentHash: p.hash, Field: p.field, Name: name, Commit: p.commit, Sum: p.sum, Say: p.say, NeedHash: p.role != "project" && p.role != "previous release"}
}

// lockCommit is the commit lock holds the tag of the release l pins at, ""
// when the lock holds another release or none, or holds no commit.
func lockCommit(l project.Loaded, lock *model.LockRecord) string {
	if lock == nil || l.Pin.Version == "" || lock.ReleaseVersion() != l.Pin.Version || lock.First().Release != l.Pin.Rulebook {
		return ""
	}
	return lock.First().Commit
}

// formRefused is the *ParentError of a pin whose content hash is empty or
// in no form this engine reads, refused in the words readPinned gives a
// refusal by Fetch, which makes this check before anything is fetched, next
// the line to run; nil for a pin whose hash is in form. readPinned asks it
// of every read, so a run that reads the cache alone refuses the pin as one
// that fetches does.
func (p pinned) formRefused(next string) *ParentError {
	err := release.WantForm(p.want())
	if _, ok := errors.AsType[*release.Refused](err); ok {
		return p.unread(err, next)
	}
	return nil
}

// notFetched is the *ParentError of a pin not fetched, for why, err the
// cause.
func (p pinned) notFetched(why, next string, err error) *ParentError {
	return &ParentError{Msg: p.role + " not fetched: " + p.name() + ": " + why, Why: why, Next: next, Err: err}
}

// unread is the *ParentError of a release that could not be read, err the
// cause: a refusal says "refused (cause): what was seen", from the fetch
// or from the bundle's own digest, and anything else says err.
func (p pinned) unread(err error, next string) *ParentError {
	if r, ok := errors.AsType[*release.Refused](err); ok {
		msg := r.Msg
		if p.say != nil {
			if said, whole := r.Masked(p.say); whole {
				msg = said
			}
		}
		return p.notFetched(fmt.Sprintf("refused (%s): %s", r.Cause, msg), next, err)
	}
	return p.notFetched(err.Error(), next, err)
}
