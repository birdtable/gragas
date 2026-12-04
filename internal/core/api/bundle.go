package coreapi

// The one read of a pinned release's bundle (A50): the parent an overlay
// extends, and each import, at the version and content hash rulebook.yaml
// pins. Every command that reads a parent's or an import's bundle reads it
// through readPinned, and nothing else in the engine calls release.Fetch,
// release.Held or contract.ReadBundle on one (TestOnePathReadsAPinnedBundle
// holds it). The release is fetched by release.Fetch into the releases
// cache, or read from it by release.Held when the run fetches nothing,
// either way held to the content hash the maintainer gave and to its digest
// list (S67, S69); nothing is signed. The core fetches nothing itself: the
// Remote port does (arch.ports.8, arch.ports.14).

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// BundlePath is where a release holds its bundle, relative to the tag's
// root. The digest list names it, so it is read only once it has its digest.
const BundlePath = "release/bundle.json"

// Releases is how a command reads the releases its rulebook pins.
type Releases struct {
	// Cache is the releases cache folder, "" for none: no release is read
	// or fetched, and each pin says it was not fetched.
	Cache string
	// Contracts is the Schema port over the contract's schemas a bundle is
	// read by. A nil Contracts reads no bundle.
	Contracts port.Schema
	// Fetch says a release the cache does not hold is fetched into it.
	// False reads the cache alone: check, validate and resolve, which write
	// nothing, and a plan without --apply fetch nothing (M5-13, A10).
	Fetch bool
	// Again is the line to type to read the release again: the same
	// command with --apply, for a command that writes. "" is a command
	// that never fetches, and names none.
	Again string
}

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

// notFetched is the *ParentError of a pin not fetched, for why, err the
// cause.
func (p pinned) notFetched(why, next string, err error) *ParentError {
	return &ParentError{Msg: p.role + " not fetched: " + p.name() + ": " + why, Why: why, Next: next, Err: err}
}

// parentPin is the pin of the book's parent, false for a book that is no
// overlay with a parent.
func parentPin(b model.Book) (pinned, bool) {
	e := b.Identity.Extends
	if b.Identity.Kind != model.KindOverlay || e == nil {
		return pinned{}, false
	}
	return pinned{role: "parent", rulebook: e.Rulebook, version: e.Version, source: e.Source, hash: string(e.ContentHash),
		field: format.IdentityFile + ": extends.content_hash"}, true
}

// importPins are the pins of the book's imports, in the identity's order.
func importPins(b model.Book) []pinned {
	out := make([]pinned, 0, len(b.Identity.Imports))
	for i, im := range b.Identity.Imports {
		out = append(out, pinned{role: "import", rulebook: im.Rulebook, version: im.Version, source: im.Source, hash: string(im.ContentHash),
			field: fmt.Sprintf("%s: imports[%d].content_hash", format.IdentityFile, i)})
	}
	return out
}

// ParentError is a pinned release a command cannot read: one not in the
// releases cache of a run that fetches nothing, one that could not be
// fetched or was refused, a pin that is not a version, or a bundle in a
// contract newer than this engine. It matches ErrNotReady, and its message
// is the sentence alone, without the closing word.
type ParentError struct {
	// Msg names the pin and what is not ready about it.
	Msg string
	// Why is the cause alone, without the pin, "" when Msg says no more:
	// what a notice of the pin names.
	Why string
	// Next is the line to type, "" for the caller's own.
	Next string
	// Err is what the fetch or the bundle's reader answered, if anything:
	// port.ErrNotFetched for a release the cache does not hold, a
	// *release.Refused for one refused.
	Err error
}

func (e *ParentError) Error() string { return e.Msg }

// Is matches ErrNotReady.
func (e *ParentError) Is(target error) bool { return target == ErrNotReady }

func (e *ParentError) Unwrap() error { return e.Err }

// RefusedRelease is whether err is a pinned release refused: one without the
// pin's content hash, or whose files are not the ones its digest list
// holds. Such a run ends refused, not not ready: fetching it again does not
// mend it.
func RefusedRelease(err error) bool {
	_, ok := errors.AsType[*release.Refused](err)
	return ok && errors.Is(err, ErrNotReady)
}

// planRefusal is err as a change's plan answers it: a pinned release refused
// is the plan's refusal, with what to mend; any other error is itself.
func planRefusal(err error, pin pinned, again string) error {
	if !RefusedRelease(err) {
		return err
	}
	hint := "hold " + pin.field + " to the content hash the " + pin.role + "'s maintainer gives for " + pin.name()
	if again != "" {
		hint += ", then run " + again
	}
	return &lifecycle.Refusal{Msg: err.Error(), Hint: hint}
}

// NextOf is the line a *ParentError in err names to type, or or when it
// names none.
func NextOf(err error, or string) string {
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Next != "" {
		return pe.Next
	}
	return or
}

// pinnedRelease is a release readPinned read: its bundle, and how.
type pinnedRelease struct {
	pin    pinned
	source string
	doc    mc.BundleDocument
	// fresh says this read fetched it.
	fresh bool
}

// unwithdrawn says what readPinned does not read (M5-13 leaves it to the
// withdrawn list's own change).
const unwithdrawn = "no withdrawn list was read, so whether this release is withdrawn is not known"

// section is the plan's account of the release: fetched, when fresh says a
// reading of this plan fetched it, or read from the cache and nothing
// fetched.
func (r pinnedRelease) section(fresh bool) model.Section {
	held := "held to " + r.pin.field + " " + r.pin.hash
	line := "read from the releases cache, " + held + "; nothing was fetched"
	if fresh {
		line = "fetched release " + r.pin.version + " of " + r.pin.rulebook + " from " + r.source + " into the releases cache, " + held
	}
	return model.Section{Title: "The " + r.pin.role + " " + r.pin.name(), Lines: []string{line, unwithdrawn}}
}

// readPinned is the bundle of the release pin names, held to its content
// hash and digest list. With rs.Fetch a release the cache does not hold is
// fetched; without, it is a *ParentError matching port.ErrNotFetched that
// names the fetch as the first step. A release refused is a *ParentError
// naming the cause, and release.Fetch leaves nothing of it in the cache;
// one that cannot be fetched, git missing or the source unreachable, is a
// *ParentError naming the pin. No withdrawn list is read here (nil to
// Fetch), so nothing is said of a withdrawal.
func readPinned(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
	if !versionText(pin.version) {
		return pinnedRelease{}, &ParentError{Msg: fmt.Sprintf("%s pins the %s %s at %q, which is not a version; gragas validate lists it", format.IdentityFile, pin.role, pin.rulebook, pin.version)}
	}
	if rs.Cache == "" {
		return pinnedRelease{}, pin.notFetched("no cache folder is set, so no release is read or fetched", rs.Again, nil)
	}
	source := pin.source
	if source == "" {
		source = pin.rulebook
	}
	want := release.Want{Source: source, Version: pin.version, ContentHash: pin.hash, Field: pin.field}
	var got release.Fetched
	var err error
	if rs.Fetch {
		got, err = release.Fetch(ctx, p.Remote, p.Tree, rs.Cache, want, nil)
	} else {
		got, err = release.Held(ctx, p.Remote, p.Tree, rs.Cache, want)
	}
	if errors.Is(err, port.ErrNotFetched) && rs.Again == "" {
		return pinnedRelease{}, &ParentError{Err: err,
			Msg: fmt.Sprintf("the %s %s is not in the releases cache, and this command fetches nothing: release %s of %s from %s, held to %s %s, is fetched by a command that reads it run with --apply (rule exclude, rule include, bind, rebind or unbind)",
				pin.role, pin.name(), pin.version, pin.rulebook, source, pin.field, pin.hash)}
	}
	if errors.Is(err, port.ErrNotFetched) {
		return pinnedRelease{}, &ParentError{Err: err, Next: rs.Again,
			Msg: fmt.Sprintf("the %s %s is not in the releases cache, and a run without --apply fetches nothing: the first step of the plan is to fetch release %s of %s from %s, held to %s %s",
				pin.role, pin.name(), pin.version, pin.rulebook, source, pin.field, pin.hash)}
	}
	if r, ok := errors.AsType[*release.Refused](err); ok {
		return pinnedRelease{}, pin.notFetched(fmt.Sprintf("refused (%s): %s", r.Cause, r.Msg), rs.Again, err)
	}
	if err != nil {
		return pinnedRelease{}, fmt.Errorf("the %s %s: %w", pin.role, pin.name(), err)
	}
	data, err := listedBundle(p.Tree, got)
	if err != nil {
		return pinnedRelease{}, pin.notFetched(err.Error(), rs.Again, err)
	}
	if rs.Contracts == nil {
		return pinnedRelease{}, fmt.Errorf("this build reads no contract document, so the bundle of the %s %s cannot be read", pin.role, pin.name())
	}
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: rs.Contracts, Files: p.Assets})
	if _, ok := errors.AsType[*contract.NotReady](err); ok {
		return pinnedRelease{}, &ParentError{Msg: "the bundle of the " + pin.role + " " + pin.name() + ": " + err.Error(), Err: err}
	}
	if err != nil {
		return pinnedRelease{}, fmt.Errorf("the bundle of the %s %s in the releases cache: %w", pin.role, pin.name(), err)
	}
	return pinnedRelease{pin: pin, source: source, doc: doc, fresh: got.Fresh}, nil
}

// listedBundle is the bytes of the release's bundle, once they have the
// digest its list gives: a release that lists no bundle is refused, and so
// is one whose bundle changed after the list was held to it.
func listedBundle(tree port.Tree, got release.Fetched) ([]byte, error) {
	want := ""
	for _, e := range got.List.Files {
		if e.Path == BundlePath {
			want = e.Digest
		}
	}
	if want == "" {
		return nil, &release.Refused{Cause: release.FileMissing, Msg: "the release lists no " + BundlePath + ", so none of its rules can be read"}
	}
	data, err := tree.Read(got.Root, BundlePath)
	if err != nil {
		return nil, fmt.Errorf("read %s of the release: %w", BundlePath, err)
	}
	if digest.Hex(data) != want {
		return nil, &release.Refused{Cause: release.FileChanged, Msg: BundlePath + " changed after the release was held to its digest list, and it is not read"}
	}
	return data, nil
}

// parentBundle is the bundle of the book's parent: nil for a book that is no
// overlay with a parent, a *ParentError for one that cannot be read.
func parentBundle(ctx context.Context, p port.Ports, rs Releases, b model.Book) (*pinnedRelease, error) {
	pin, ok := parentPin(b)
	if !ok {
		return nil, nil
	}
	r, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// planParent is parentBundle as a change's plan reads it: a parent refused
// is the plan's refusal, which names the pin to mend.
func planParent(ctx context.Context, p port.Ports, rs Releases, b model.Book) (*pinnedRelease, error) {
	r, err := parentBundle(ctx, p, rs, b)
	if pin, ok := parentPin(b); ok && err != nil {
		return nil, planRefusal(err, pin, rs.Again)
	}
	return r, err
}

// composedOf is the parent and the imports of the book as format's contract
// checks read them, each read through readPinned; one that cannot be read is
// left out, with why, which its notice names. With no releases cache the
// book is composed of nothing, and each pin's notice is the plain one. An
// error that is no pin's to say, a build with no contract schemas, ends the
// load.
func composedOf(ctx context.Context, p port.Ports, rs Releases, b model.Book) (format.Composed, error) {
	var c format.Composed
	if rs.Cache == "" {
		return c, nil
	}
	if pin, ok := parentPin(b); ok {
		f, why, err := foreignOf(ctx, p, rs, pin)
		if err != nil {
			return c, err
		}
		c.Parent = f
		c.ParentWhy = why
	}
	for _, pin := range importPins(b) {
		f, why, err := foreignOf(ctx, p, rs, pin)
		if err != nil {
			return c, err
		}
		if f != nil {
			c.Imports = append(c.Imports, *f)
			continue
		}
		if c.ImportWhy == nil {
			c.ImportWhy = map[string]string{}
		}
		c.ImportWhy[pin.name()] = why
	}
	return c, nil
}

// foreignOf is the pinned release as format's contract checks read it: its
// part slugs, its rules' ids and aliases, and its checker code by name,
// publisher and tool. A release not in the cache of a run that fetches
// nothing is left out with no why, so its notice is the plain one; one that
// could not be read is left out naming why.
func foreignOf(ctx context.Context, p port.Ports, rs Releases, pin pinned) (*format.Foreign, string, error) {
	r, err := readPinned(ctx, p, rs, pin)
	doc := r.doc
	if pe, ok := errors.AsType[*ParentError](err); ok {
		// A run that fetches nothing, check, says only that the release was
		// not fetched when the cache does not hold it or there is no git to
		// read the cache with: its notice is the one it always gave.
		_, noGit := errors.AsType[*release.NotReady](err)
		if errors.Is(err, port.ErrNotFetched) || (noGit && !rs.Fetch) {
			return nil, "", nil
		}
		why := pe.Why
		if why == "" {
			why = pe.Msg
		}
		return nil, why, nil
	}
	if err != nil {
		return nil, "", err
	}
	f := &format.Foreign{Rulebook: pin.rulebook, Version: pin.version}
	for _, part := range doc.Structure.Parts {
		f.Parts = append(f.Parts, string(part.Slug))
	}
	// The rules as resolve reads them, status, strength and bindings, which
	// a tightening of one is weighed against, with the aliases the contract
	// checks read.
	f.Rules = parentLayer(pin.rulebook, &doc).Book.Rules
	for i, r := range doc.Rules {
		for _, a := range r.Aliases {
			f.Rules[i].Aliases = append(f.Rules[i].Aliases, model.RuleID(a))
		}
	}
	for _, c := range doc.CheckerCode {
		f.CheckerCode = append(f.CheckerCode, model.CheckerArtifact{Name: string(c.Name), Publisher: string(c.Publisher), Tool: string(c.Tool)})
	}
	return f, "", nil
}
