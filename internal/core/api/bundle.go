package coreapi

// The one read of a pinned release's content (A50): the parent an overlay
// extends, and each import, at the version and content hash rulebook.yaml
// pins. Every command that reads what a parent or an import says reads it
// through readPinned, and nothing else in the engine calls release.Fetch,
// release.Held or tableContent on one (TestOnePathReadsAPinnedRelease
// holds it). The release is fetched by release.Fetch into the releases
// cache, or read from it by release.Held when the run fetches nothing,
// either way held to the content hash the maintainer gave and to its digest
// list (S67, S69); nothing is signed. The core fetches nothing itself: the
// Remote port does (arch.ports.8, arch.ports.14).

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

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
	// nothing, and a plan without --apply fetch nothing (A10).
	Fetch bool
	// Again is the line to type to read the release again: the same
	// command with --apply, for a command that writes. "" is a command
	// that never fetches, and names none.
	Again string
	// Say is SayBeforeCut over the run's names list, for the messages of a
	// fetch that names a source cut to a length.
	Say func(word string) string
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
	// unheld says a pin refused for its content hash's form names a
	// release the cache does not hold, or that no git could read.
	unheld bool
}

func (e *ParentError) Error() string { return e.Msg }

// Is matches ErrNotReady.
func (e *ParentError) Is(target error) bool { return target == ErrNotReady }

func (e *ParentError) Unwrap() error { return e.Err }

// tablesRefused is whether err is a rulebook's tables refused, by the store or
// as making no book.
func tablesRefused(err error) bool {
	return errors.Is(err, port.ErrRulebookRefused) || errors.Is(err, format.ErrBadTables)
}

// RefusedRelease is whether err is a pinned release refused: one without the
// content hash it is held to, or whose files are not the ones its fingerprint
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
	hold := "hold " + pin.field + " to the content hash the " + pin.role + "'s maintainer gives for " + pin.name()
	if pin.field == lockFingerprint {
		// a lock is never edited by hand
		hold = holdHint(pin)
	}
	hint := wayOut(err, pin, hold)
	if again != "" {
		hint += ", then run " + again
	}
	return &release.Refusal{Msg: err.Error(), Hint: hint, Advice: true}
}

// NextOf is the line a *ParentError in err names to type, or or when it
// names none.
func NextOf(err error, or string) string {
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Next != "" {
		return pe.Next
	}
	if IsUnrunPlugin(err) {
		next, _ := PluginNext(err)
		return next
	}
	return or
}

// pinnedRelease is a release readPinned read: what it says, and how.
type pinnedRelease struct {
	releaseContent
	pin    pinned
	source string
	// fresh says this read fetched it.
	fresh bool
	// held is the release as the cache holds it, fetched, or filled from the
	// installed package: its files and their digests.
	held release.Fetched
	// moved is set when the lock held the tag at another commit than it
	// names now: a warning, the release is the same one.
	moved *release.Moved
}

// readPinned is the bundle of the release pin names, held to its content
// hash and fingerprint. With rs.Fetch a release the cache does not hold is
// fetched; without, it is a *ParentError matching port.ErrNotFetched that
// names the fetch as the first step, or, for a command that never fetches,
// names gragas fetch --apply for a parent. A release refused is a *ParentError
// naming the cause, and release.Fetch leaves nothing of it in the cache;
// one that cannot be fetched, git missing or the source unreachable, is a
// *ParentError naming the pin. No withdrawn list is read here (nil to
// Fetch), so nothing is said of a withdrawal. A release that asks for a newer
// gragas than pin.engine is *olderEngine, once it is held to its hash.
// Beside a refusal the answer is empty, but for a bad checker table, where it
// holds the tag and nothing else, so no caller takes a refused release's files.
// For a pin that asks for the copy alone the read ends where the release is
// held, and no table of it is read.
func readPinned(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
	pin.say = rs.Say
	if !versionText(pin.version) {
		return pinnedRelease{}, &ParentError{Msg: fmt.Sprintf("%s pins the %s %s at %q, which is not a version; gragas validate lists it", format.IdentityFile, pin.role, pin.rulebook, pin.version)}
	}
	if rs.Cache == "" {
		return pinnedRelease{}, pin.notFetched("no cache folder is set, so no release is read or fetched", rs.Again, nil)
	}
	want := pin.want()
	// A pin whose content hash is empty or in no form is refused, as Fetch
	// refuses it before it fetches, so a run that fetches nothing names the
	// refusal, not a fetch that would be refused. Such a run reads the cache
	// first, as main always has, and marks the refusal of a release the
	// cache does not hold, or that no git can read, so validate and check
	// keep their plain notice for it (foreignOf).
	refused := pin.formRefused(rs.Again)
	if refused != nil && rs.Fetch {
		return pinnedRelease{}, refused
	}
	var got release.Fetched
	var err error
	medium := p.Medium
	if pin.through != nil {
		medium = pin.through
	}
	if rs.Fetch {
		got, err = release.Fetch(ctx, port.Readers{Medium: medium, Remote: p.Remote}, p.Tree, rs.Cache, want, nil)
	} else {
		got, err = release.Held(ctx, medium, p.Remote, p.Tree, rs.Cache, want)
	}
	if refused != nil {
		_, noGit := errors.AsType[*release.NotReady](err)
		refused.unheld = noGit || errors.Is(err, port.ErrNotFetched)
		return pinnedRelease{}, refused
	}
	if errors.Is(err, port.ErrNotFetched) {
		return pinnedRelease{}, pin.absent(err, rs.Again, want.Source)
	}
	if older := pin.engineHolds(got.List, err); older != nil {
		return pinnedRelease{}, older
	}
	if err != nil {
		return pinnedRelease{}, pin.unread(err, rs.Again)
	}
	if pin.copyAlone {
		return pinnedRelease{pin: pin, source: want.Source, fresh: got.Fresh, held: got, moved: got.Moved}, nil
	}
	content, err := tableContent(ctx, p, rs, got)
	got.List.FormBytes = nil // and this too
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.Cause == release.CheckerBad {
		return pinnedRelease{held: release.Fetched{Tag: got.Tag}}, pin.unread(err, rs.Again)
	}
	if err != nil {
		// tables refused are the release's own fault, read well from the cache
		if !tablesRefused(err) {
			err = release.InCache(err)
		}
		return pinnedRelease{}, pin.unread(err, rs.Again)
	}
	releasedParent(content.book.Identity.Extends)
	return pinnedRelease{releaseContent: content, pin: pin, source: want.Source, fresh: got.Fresh, held: got, moved: got.Moved}, nil
}

// heldCopy is the release pin names as the cache holds it, by a fill of this
// read too: readPinned's own read, asked for the copy alone.
func heldCopy(ctx context.Context, p port.Ports, rs Releases, pin pinned) (release.Fetched, error) {
	pin.copyAlone = true
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return release.Fetched{}, err
	}
	return got.held, nil
}

// absent is the error for a release the cache does not hold, on a run that
// fetches nothing: it says what would fetch it.
func (pin pinned) absent(err error, again, source string) error {
	if again == "" && pin.role == "parent" {
		return &ParentError{Err: err, Next: FetchParentLine,
			Msg: fmt.Sprintf("the parent %s is not in the releases cache, and this command fetches nothing: release %s of %s from %s, held to %s %s, is fetched by %s",
				pin.name(), pin.version, pin.rulebook, source, pin.field, pin.hash, FetchParentLine) + project.PackageLeft(err)}
	}
	if again == "" {
		return &ParentError{Err: err,
			Msg: fmt.Sprintf("the %s %s is not in the releases cache, and this command fetches nothing: release %s of %s from %s, held to %s %s, is fetched by a command that reads it run with --apply (rule exclude, rule include, bind, rebind or unbind)",
				pin.role, pin.name(), pin.version, pin.rulebook, source, pin.field, pin.hash) + project.PackageLeft(err)}
	}
	return &ParentError{Err: err, Next: again,
		Msg: fmt.Sprintf("the %s %s is not in the releases cache, and a run without --apply fetches nothing: the first step of the plan is to fetch release %s of %s from %s, held to %s %s",
			pin.role, pin.name(), pin.version, pin.rulebook, source, pin.field, pin.hash) + project.PackageLeft(err)}
}

// parentBundle is the bundle of the book's parent: nil for a book that is no
// overlay with a parent, a *ParentError for one that cannot be read.
func parentBundle(ctx context.Context, p port.Ports, rs Releases, b model.Book) (*pinnedRelease, error) {
	pin, ok := parentPin(b)
	if !ok {
		return nil, nil
	}
	if b.Identity.Extends.SourceRefused {
		// the value is another party's and may hold a secret, so it is not said
		return nil, &ParentError{Msg: "parent not fetched: identity.extends.source of the release is no https:// or ssh:// address a release carries, so nothing is fetched from it for the parent " +
			pin.rulebook + " " + pin.version}
	}
	r, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return nil, err
	}
	return &r, nil
}
