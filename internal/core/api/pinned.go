package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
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
}

func (p pinned) name() string { return p.rulebook + " " + p.version }

// want is the release the pin names, fetched from its source, or from the
// rulebook's name when it names none.
func (p pinned) want() release.Want {
	source := p.source
	if source == "" {
		source = p.rulebook
	}
	return release.Want{Source: source, Version: p.version, ContentHash: p.hash, Field: p.field}
}

// formRefused is the *ParentError of a pin whose content hash is empty or
// in no form this engine reads, refused in the words readPinned gives a
// refusal by Fetch, which makes this check before anything is fetched, next
// the line to run; nil for a pin whose hash is in form. readPinned asks it
// before the cache, which holds no release for such a pin, so a run that
// reads the cache alone refuses the pin as one that fetches does.
func (p pinned) formRefused(next string) error {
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
		return p.notFetched(fmt.Sprintf("refused (%s): %s", r.Cause, r.Msg), next, err)
	}
	return p.notFetched(err.Error(), next, err)
}
