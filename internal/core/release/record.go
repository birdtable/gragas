package release

import "github.com/birdtable/gragas/internal/model"

// Record is what the history line of a change says, besides who, when and the
// plan digest. It mirrors the history entry the format context writes: this
// context cannot import format.
type Record struct {
	// Kind is the slug of what the command did, such as release or withdraw.
	Kind string
	// Entity is the entity kind and its key, such as release:1.2.0.
	Entity string
	// Before is the lifecycle fields before; nil for a new entity.
	Before *model.Lifecycle
	// After is the lifecycle fields after; the status is always set.
	After model.Lifecycle
	// Decision is the slug of the decision the change records, "" for none.
	Decision string
	// Reverts is the digest of the history entry an undo takes back, "" for none.
	Reverts model.Digest
}

// Refusal is a request the context will not carry out, with the line that
// tells a person what to type instead (cli.errors.2).
type Refusal struct {
	// Msg says what is wrong, in words a person reads.
	Msg string
	// Hint says what to do about it.
	Hint string
	// Advice is whether Hint is words to act on. Left out, Hint is a line to
	// type, which is given whole or not at all.
	Advice bool
	// Word is the closing word, "" for refused: usage for a request that
	// asks for what the state does not allow, not ready for one a later
	// release of a parent could allow.
	Word model.Word
}

func (r *Refusal) Error() string { return r.Msg }
