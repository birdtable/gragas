package release

import (
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// Cause is why a fetched release, its digest list or a withdrawn list was
// refused, one word a test and a caller can match.
type Cause string

// The causes of a refusal.
const (
	// HashEmpty is a pin or an identity entry with no content hash: the
	// maintainer gives it (S67 at init, S69 for an import added later), and
	// nothing is fetched without it.
	HashEmpty Cause = "hash-empty"
	// HashForm is a content hash in no form this engine reads: it is "t2:"
	// (the tree's fingerprint) and 64 lowercase hex digits, and nothing else.
	HashForm Cause = "hash-form"
	// HashMismatch is a release whose tree has another fingerprint than the one
	// its tag's message states or the maintainer's content hash gives.
	HashMismatch Cause = "hash-mismatch"
	// TagMessageBad is a tag whose message is not a release's: a first line of
	// another shape, or a fingerprint that is no tree sum.
	TagMessageBad Cause = "tag-message-bad"
	// TagNotAnnotated is a release tag that is lightweight, so it states
	// nothing, and was given no content hash to hold it to.
	TagNotAnnotated Cause = "tag-not-annotated"
	// Legacy is a release in the layout this engine no longer reads: a tree
	// with a release/ folder.
	Legacy Cause = "legacy-layout"
	// FileChanged is a file whose bytes are not those the release was held to.
	FileChanged Cause = "file-changed"
	// FileMissing is a release that holds no rulebook.json: its tree has the
	// fingerprint stated or given, and init may replace a pin that names it.
	FileMissing Cause = "file-missing"
	// FileNotPlain is an entry of the tag that is no plain file: a link, a
	// device, a pipe, or one past the bound a release file is read to.
	FileNotPlain Cause = "file-not-plain"
	// PluginBad is a plugin in the release whose manifest is not one this
	// engine takes, or not of the tool, version and module it lies with.
	PluginBad Cause = "plugin-bad"
	// NotInstallable is a release that is no package an installer takes as it
	// stands: a name it leaves out, or a package.json or .gitattributes that is
	// not the one gragas release writes.
	NotInstallable Cause = "not-installable"
	// ListedName is a release that holds a name on the names list, in a path
	// or in the text of a file. Its words say neither which name nor where.
	ListedName Cause = "listed-name"
	// CheckerBad is a release whose checker table and the files under checkers/
	// do not agree, or a row of it whose words are not of the form they have.
	CheckerBad Cause = "checker-bad"
	// Outside is a fetched folder that is not below the releases cache.
	Outside Cause = "outside"
	// WithdrawnMalformed is a withdrawn list that breaks its format.
	WithdrawnMalformed Cause = "withdrawn-malformed"
	// WithdrawnRewritten is a withdrawn list that drops or changes an entry
	// the list kept on this machine holds: the list only grows (A9).
	WithdrawnRewritten Cause = "withdrawn-rewritten"
)

// Refused is a release, a digest list or a withdrawn list refused, naming
// the cause and what was seen. A refused release is never kept in the
// releases cache, and nothing reads it.
type Refused struct {
	// Cause is the one word of the refusal.
	Cause Cause
	// Msg is the sentence that names what was seen.
	Msg string
	// NotBuilt says nothing in the release shows that it was made with
	// gragas release. Msg then holds MadeFirst, or NoTable where the release
	// holds no rulebook.json (FileMissing).
	NotBuilt bool
	// Given says, of a HashMismatch, that the hash the tree does not have is
	// the one Want gives, and not the one the tag's message states.
	Given bool
	// format and args are what Msg was made of, for Masked.
	format string
	args   []any
}

// MadeFirst is the next step over a release that does not show it was made
// with gragas release. Every refusal of such a release says it, but one that
// says NoTable.
const MadeFirst = "a project is set up on a release made with gragas release, and this version states none, so the rulebook's owner makes one first"

// NoTable is what is known of a release that holds no rulebook.json, as it
// follows the release's name. It may have been made with gragas release, so
// nothing here says that it was not.
const NoTable = "holds no " + RulebookTable + ", so it was made for an older gragas or is not a built release, and this gragas does not read it"

func (e *Refused) Error() string { return e.Msg }

// Masked is Msg with mask laid on each word it names before the word is cut
// or quoted, and whether it can be said again so: refuse was given each word as
// it was read, as a word, a value or a string. It cannot where a word was given cut, or
// where the refusal carries the text of an error, whose words came ready made,
// other than a syntax error's, which says its document's words apart.
func (e *Refused) Masked(mask func(string) string) (string, bool) {
	if e.format == "" {
		return "", false
	}
	args := slices.Clone(e.args)
	for i, a := range args {
		switch a := a.(type) {
		case cut:
			args[i] = cut(mask(string(a)))
		case word:
			args[i] = word(mask(string(a)))
		case value:
			args[i] = clip(mask(ordered.Repr(maskedIn(a.read, mask))))
		case string:
			if clipped(a) {
				return "", false
			}
			args[i] = mask(a)
		case error:
			syntax, ok := errors.AsType[*ordered.SyntaxError](a)
			if !ok || !syntax.Apart() {
				return "", false
			}
			args[i] = fmt.Sprintf("%v: %s", ordered.ErrSyntax, syntax.Said(mask))
		case int, int64:
		default:
			return "", false
		}
	}
	return fmt.Sprintf(e.format, args...), true
}

// word is a word a refusal names, given as it was read and said as Shown says
// it, so that Masked finds it whole.
type word string

func (w word) String() string { return Shown(string(w)) }

// cut is a free text a refusal names, given whole and said cut, so that Masked
// finds a word the cut would fall inside.
type cut string

func (c cut) String() string { return clip(string(c)) }

// value is a value a refusal names, of any shape, given as it was read and said
// as its repr, cut. Masked masks each word in it before the repr escapes it, and
// the repr once more, before the cut.
type value struct{ read any }

func (v value) String() string { return clip(ordered.Repr(v.read)) }

// maskedIn is v with mask laid on each of its texts and keys.
func maskedIn(v any, mask func(string) string) any {
	switch v := v.(type) {
	case string:
		return mask(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = maskedIn(x, mask)
		}
		return out
	case *ordered.Map:
		out := ordered.NewMap(0)
		for _, k := range v.Keys() {
			out.Set(mask(k), maskedIn(v.Val(k), mask), v.KeyLine(k))
		}
		return out
	}
	return v
}

// Word is the closing word a refused release ends on.
func (e *Refused) Word() model.Word { return model.Refused }

func refuse(c Cause, format string, args ...any) *Refused {
	return &Refused{Cause: c, Msg: fmt.Sprintf(format, args...), format: format, args: args}
}

// notBuilt refuses a release that does not show it was made with gragas
// release: what was seen, then MadeFirst.
func notBuilt(c Cause, format string, args ...any) *Refused {
	r := refuse(c, format+": "+MadeFirst, args...)
	r.NotBuilt = true
	return r
}

// noTable refuses a release that holds no rulebook.json.
func noTable() *Refused {
	r := refuse(FileMissing, "the release "+NoTable)
	r.NotBuilt = true
	return r
}

// notStated is notBuilt for a tag that states no fingerprint. Its tree may be
// a built release all the same, so it also names the flag for a person who has
// the hash from the owner.
func notStated(c Cause, format string, args ...any) *Refused {
	r := notBuilt(c, format, args...)
	const hashFlag = "; --content-hash is for somebody who knows that this one was built and has its hash from the owner"
	r.Msg += hashFlag
	r.format += hashFlag
	return r
}

// NotReady is a release, or a withdrawn list, of a version newer or older
// than this engine reads, naming both versions. Nothing of it is read.
type NotReady struct {
	// What is the version that was not read: "format", "contract", "digest
	// list" or "withdrawn list".
	What string
	// Theirs is the version the release or the list names.
	Theirs string
	// Ours is the version this engine reads.
	Ours string
	// MinEngine is the release's List.MinEngine, so a build that is older than
	// the release asks for can say which one reads it.
	MinEngine string
	// Msg is the sentence that names both.
	Msg string
	// Err is the cause, when there is one: a Remote with no git.
	Err error
}

func (e *NotReady) Error() string { return e.Msg }

func (e *NotReady) Unwrap() error { return e.Err }

// Word is the closing word a release this engine cannot read ends on.
func (e *NotReady) Word() model.Word { return model.NotReady }

// CacheError is a failure to read a copy the releases cache holds: the source
// has no part in it. Its words are the cause's own.
type CacheError struct{ Err error }

func (e *CacheError) Error() string { return e.Err.Error() }

func (e *CacheError) Unwrap() error { return e.Err }

// InCache is err, from a read of the cache alone, as a *CacheError. A release
// refused, one this run or engine cannot read, a source in no form this machine
// fetches from and a source that could not be looked at are no fault of the
// cache and stay as they are.
func InCache(err error) error {
	if errors.Is(err, port.ErrSourceForm) || errors.Is(err, port.ErrSourceUnread) {
		return err
	}
	if _, refused := errors.AsType[*Refused](err); refused {
		return err
	}
	if _, notReady := errors.AsType[*NotReady](err); notReady {
		return err
	}
	return &CacheError{Err: err}
}
