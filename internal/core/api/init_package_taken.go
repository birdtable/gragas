package coreapi

// What a plan of init says and writes of the installed package a command names.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// packageTaken is what a plan of init says and writes of the named package.
type packageTaken struct {
	// at is the place for the lock, "" where the package is not taken.
	at string
	// left is the line that says why a named package is not taken.
	left string
}

// over is the package's place for a lock that named was before: the one taken,
// else was.
func (t packageTaken) over(was string) string {
	if t.at != "" {
		return t.at
	}
	return was
}

// reading is the release the form names, and f with its hash where the form
// gives none, and with what becomes of the package it names (taking).
func (f ProjectInit) reading(ctx context.Context, p port.Ports) (ProjectInit, pinnedRelease, error) {
	got, err := readRelease(ctx, p, f)
	if err != nil {
		return f, got, err
	}
	if f.ContentHash == "" {
		f.ContentHash = got.held.Hash
	}
	f, err = f.taking(ctx, p, got.held)
	return f, got, err
}

// taking is f with what becomes of the package it names beside the release got.
// The package's place is written only once its files were held to the release's
// own list, a fetched copy's too: a copy that was filled before says nothing of
// what is installed now. Where no tag states the release's fingerprint the
// package is not taken.
func (f ProjectInit) taking(ctx context.Context, p port.Ports, got release.Fetched) (ProjectInit, error) {
	if f.Installed.named() == "" {
		return f, nil
	}
	at, err := f.Installed.place(ctx, p)
	if err != nil {
		return f, err
	}
	stated, err := release.TagStates(got.Tag, f.Rulebook, f.Version)
	if err != nil {
		return f, fmt.Errorf("read what the release's tag states: %w", err)
	}
	if stated == "" {
		why := "its tag states no fingerprint"
		if got.Tag.Folder {
			why = "its source is a versions folder, which has no tag to state its fingerprint"
		}
		f.taken.left = "the installed package at " + copyPath(at) + " is not taken: " + why
		return f, nil
	}
	if err := f.Installed.installed(p, at).differs(ctx, digestsOf(got)); err != nil {
		if ctx.Err() != nil {
			return f, ctx.Err()
		}
		return f, notTheRelease(at, f.Rulebook+" "+f.Version, err)
	}
	f.taken.at = at
	return f, nil
}

// digestsOf is the files of got, each path with its digest, as a package is
// compared with them.
func digestsOf(got release.Fetched) map[string]string {
	held := make(map[string]string, len(got.List.Files))
	for _, e := range got.List.Files {
		held[e.Path] = e.Digest
	}
	return held
}

// readFrom is where a plan says the release got was read from.
func (f ProjectInit) readFrom(got release.Fetched) string {
	switch {
	case !got.Filled:
		return "fetched from " + f.Source
	case f.taken.at != "":
		return "taken from the installed package at " + copyPath(f.taken.at) + ", and not fetched from " + f.Source + ","
	}
	return "read from the copy an installed package filled, and not fetched from " + f.Source + ","
}

// takenLines is what a plan says of the named package beside where the release
// was read from: why it is not taken, or that a fetched release's lock names it.
func (f ProjectInit) takenLines(got release.Fetched) []string {
	switch {
	case f.taken.left != "":
		return []string{f.taken.left}
	case f.taken.at != "" && !got.Filled:
		return []string{"the lock names the installed package at " + copyPath(f.taken.at) + ", which holds the same files"}
	}
	return nil
}
