package release

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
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
	// ListMissing is a release whose tag holds no digest list.
	ListMissing Cause = "list-missing"
	// ListMalformed is a digest list that breaks its format: an unknown line,
	// a path that leaves the tag, a duplicate path or one out of byte order.
	ListMalformed Cause = "list-malformed"
	// FileChanged is a listed file whose bytes do not have its listed digest.
	FileChanged Cause = "file-changed"
	// FileMissing is a listed file the tag does not hold.
	FileMissing Cause = "file-missing"
	// FileUnlisted is a file of the tag the digest list does not name.
	FileUnlisted Cause = "file-unlisted"
	// FileNotPlain is an entry of the tag that is no plain file with one
	// name: a link, a device, a pipe, a file with a second name, or one past
	// the bound a release file is read to.
	FileNotPlain Cause = "file-not-plain"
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
}

func (e *Refused) Error() string { return e.Msg }

// Word is the closing word a refused release ends on.
func (e *Refused) Word() model.Word { return model.Refused }

func refuse(c Cause, format string, args ...any) *Refused {
	return &Refused{Cause: c, Msg: fmt.Sprintf(format, args...)}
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
	// Msg is the sentence that names both.
	Msg string
	// Err is the cause, when there is one: a Remote with no git.
	Err error
}

func (e *NotReady) Error() string { return e.Msg }

func (e *NotReady) Unwrap() error { return e.Err }

// Word is the closing word a release this engine cannot read ends on.
func (e *NotReady) Word() model.Word { return model.NotReady }
