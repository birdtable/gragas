package coreapi

// What a release is derived from that only coreapi can load (the bundle
// writer's Derivation is pure): the bundle of the release before it, read at
// the rulebook's last release tag, and the rulebooks a rule map is made
// toward, read as a pinned release is. Each read is held to a digest, and each
// refusal names what to mend.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseInputs reads the previous bundle and the toward-rulebooks of the
// release b is, as the part of a release.Derivation they fill. A first
// release takes no previous bundle, and no tag is read for it. Any other takes the bundle at the last release tag, and is refused
// when there is none. rank is each tool's plugin's ranking of a binding's
// value, which how two rules compare is judged by.
func releaseInputs(ctx context.Context, p port.Ports, rs Releases, root model.Root, b model.Book, first bool, rank func(tool string) link.Rank) (release.Derivation, error) {
	out := release.Derivation{First: first}
	if !first {
		prev, err := previousBundle(ctx, p, rs, root)
		if err != nil {
			return release.Derivation{}, err
		}
		out.Previous = prev
	}
	toward, err := towardBooks(ctx, p, rs, b, rank)
	if err != nil {
		return release.Derivation{}, err
	}
	out.Toward = toward
	return out, nil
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

// previousBundle is the bundle of the release at the last release tag, read
// from the tag's own tree through the history and held to the digest list the
// tag holds: the bundle must be listed, and must have its digest. No YAML is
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
	listed, err := p.History.Blob(ctx, root, tag.Commit, release.ListPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &lifecycle.Refusal{
			Msg:  fmt.Sprintf("the tag %s holds no %s, so its bundle is not held to a digest", tag.Name, release.ListPath),
			Hint: "the last release is not one this engine published; tag the release it was made from, or make this the first release",
		}
	}
	if err != nil {
		return nil, err
	}
	list, err := release.ParseList(listed)
	if err != nil {
		return nil, &lifecycle.Refusal{Msg: fmt.Sprintf("the %s of the tag %s is not read: %v", release.ListPath, tag.Name, err),
			Hint: "the last release's digest list is damaged; publish it again"}
	}
	want := ""
	for _, e := range list.Files {
		if e.Path == BundlePath {
			want = e.Digest
		}
	}
	if want == "" {
		return nil, &lifecycle.Refusal{Msg: fmt.Sprintf("the %s of the tag %s lists no %s, so none of its rules can be read", release.ListPath, tag.Name, BundlePath),
			Hint: "the last release shipped no bundle; make this the first release if no release was ever made"}
	}
	data, err := p.History.Blob(ctx, root, tag.Commit, BundlePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &lifecycle.Refusal{Msg: fmt.Sprintf("the %s of the tag %s lists %s, and the tag holds none", release.ListPath, tag.Name, BundlePath),
			Hint: "the tag was moved or the release is damaged; publish it again"}
	}
	if err != nil {
		return nil, err
	}
	if got := digest.Hex(data); got != want {
		return nil, &lifecycle.Refusal{
			Msg:  fmt.Sprintf("the %s at the tag %s has the digest %s, and the %s lists %s: the bundle of the last release is not the one it was held to", BundlePath, tag.Name, got, release.ListPath, want),
			Hint: "do not release over a bundle that changed after it was published; restore the tag's files",
		}
	}
	if rs.Contracts == nil {
		return nil, fmt.Errorf("this build reads no contract document, so the bundle of the tag %s cannot be read", tag.Name)
	}
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: rs.Contracts, Files: p.Assets})
	if _, ok := errors.AsType[*contract.NotReady](err); ok {
		return nil, &ParentError{Msg: "the bundle at the tag " + tag.Name + ": " + err.Error(), Err: err}
	}
	if err != nil {
		return nil, fmt.Errorf("the bundle at the tag %s: %w", tag.Name, err)
	}
	if v := string(doc.Release.Version); v != tag.Name[1:] {
		return nil, &lifecycle.Refusal{Msg: fmt.Sprintf("the bundle at the tag %s says it is release %s", tag.Name, v),
			Hint: "the tag names another release than its bundle; tag the commit that published it"}
	}
	return &model.Bundle{Release: model.BundleRelease{Version: string(doc.Release.Version), Date: string(doc.Release.Date)}, Book: bundleBook(doc)}, nil
}

// towardBooks are the rulebooks the book's rule maps are made toward, each
// read as a pinned release is: held when rulebook.yaml pins it by that name, as
// the parent or as an import, at its version, source and content hash, and
// read through readPinned from the same cache, digest-checked. A map toward a
// rulebook the pins do not name is refused as not held, naming the pin to add.
func towardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book, rank func(tool string) link.Rank) ([]release.Toward, error) {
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
		out = append(out, release.Toward{Book: held, Compare: ruleMapCompare(rank)})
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
