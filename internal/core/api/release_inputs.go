package coreapi

// What a release is derived from that only coreapi can load (the bundle
// writer's Derivation is pure): the bundle of the release before it, read at
// the rulebook's last release tag, and the rulebooks a rule map is made
// toward, read as a pinned release is. Each read is held to a digest, and each
// refusal names what to mend.

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// previousFor is the bundle of the release before the one being made: none for a
// first release, for which no tag is read, and otherwise the bundle at the last
// release tag, refused when the repository holds none.
func previousFor(ctx context.Context, p port.Ports, rs Releases, root model.Root, first bool) (*model.Bundle, error) {
	if first {
		return nil, nil
	}
	return previousBundle(ctx, p, rs, root)
}

// lastReleaseTag is the tag of the highest release version the repository
// holds, false when it holds none: a tag that is not a release tag is no
// release.
func lastReleaseTag(tags []model.Tag) (model.Tag, bool) {
	var last model.Tag
	found := false
	for _, t := range tags {
		if !lifecycle.IsReleaseTag(t.Name) {
			continue
		}
		if !found || model.CompareVersions(t.Name[1:], last.Name[1:]) > 0 {
			last, found = t, true
		}
	}
	return last, found
}

// previousBundle is the bundle of the release at the last release tag, read as
// a pinned release is, through readPinned: the pin is the tag's version at the
// repository's own source, with no content hash given, so the release is held
// to the fingerprint the tag's message states: the fetch refuses a tag that is
// not annotated or states none, and a tree that does not have it. No YAML is
// read in its place. A repository with no release tag is refused here, since
// the caller said this is not the first release.
func previousBundle(ctx context.Context, p port.Ports, rs Releases, root model.Root) (*model.Bundle, error) {
	tags, err := p.History.Tags(ctx, root)
	if err != nil {
		return nil, err
	}
	tag, ok := lastReleaseTag(tags)
	if !ok {
		return nil, &lifecycle.Refusal{
			Msg:  "this is not the first release, and the repository holds no release tag, so the bundle of the last release cannot be read",
			Hint: "fetch the tags of the repository (git fetch --tags), or make this the first release if no release was ever made",
		}
	}
	pin := pinned{role: "previous release", rulebook: "this rulebook", version: tag.Name[1:], source: string(root),
		field: "the fingerprint in the message of the tag " + tag.Name}
	r, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return nil, planRefusal(err, pin, rs.Again)
	}
	prev := &model.Bundle{Release: model.BundleRelease{Version: string(r.doc.Release.Version), Date: string(r.doc.Release.Date)}, Book: bundleBook(r.doc)}
	// The next release is bumped from this version, so it must be the tag's: the
	// tag picks the release read and the tag's fingerprint binds the bytes, and nothing else
	// binds the version written in them to the tag's name.
	if v := string(r.doc.Release.Version); v != pin.version {
		return nil, &lifecycle.Refusal{Msg: fmt.Sprintf("the bundle at the tag %s says it is release %s", tag.Name, v),
			Hint: "the tag names another release than its bundle; tag the commit that published it"}
	}
	return prev, nil
}

// towardBooks are the rulebooks the book's rule maps are made toward, each
// read as a pinned release is: held when rulebook.yaml pins it by that name, as
// the parent or as an import, at its version, source and content hash, and
// read through readPinned from the same cache, digest-checked. A map toward a
// rulebook the pins do not name is refused as not held, naming the pin to add.
func towardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book, cmp release.Compare) ([]release.Toward, error) {
	var out []release.Toward
	var done []string
	for _, m := range b.RuleMaps {
		if slices.Contains(done, m.Toward) {
			continue
		}
		done = append(done, m.Toward)
		pin, ok := pinFor(b, m.Toward)
		if !ok {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the rule map toward %s is made toward a rulebook that is not held: rulebook.yaml pins no parent or import of that name", m.Toward),
				Hint: "pin " + m.Toward + " in rulebook.yaml, as the parent or as an import, with its version, source and content_hash",
			}
		}
		r, err := readPinned(ctx, p, rs, pin)
		if err != nil {
			return nil, planRefusal(err, pin, rs.Again)
		}
		held := bundleBook(r.doc)
		if held.Identity.Name != m.Toward {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the release pinned for the rule map toward %s is the rulebook %s", m.Toward, held.Identity.Name),
				Hint: "hold " + pin.field + " to the content hash of " + m.Toward + " " + pin.version,
			}
		}
		out = append(out, release.Toward{Book: held, Compare: cmp})
	}
	return out, nil
}

// pinFor is the pin of the rulebook named name: the parent's, or the first
// import's, false when rulebook.yaml pins none by that name.
func pinFor(b model.Book, name string) (pinned, bool) {
	if pin, ok := parentPin(b); ok && pin.rulebook == name {
		return pin, true
	}
	for _, pin := range importPins(b) {
		if pin.rulebook == name {
			return pin, true
		}
	}
	return pinned{}, false
}
