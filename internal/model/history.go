package model

// Lifecycle is the fields of an entity that a history entry guards: a change
// to one of them is made only with its entry. Each decides.
type Lifecycle struct {
	// Status is the rule's status.
	Status Status `json:"status,omitempty"`
	// Owner is who answers for the rule.
	Owner string `json:"owner,omitempty"`
	// ReviewBy is the review-by date, as YYYY-MM-DD.
	ReviewBy string `json:"review_by,omitempty"`
	// ZeroBy is the zero-by date, as YYYY-MM-DD.
	ZeroBy string `json:"zero_by,omitempty"`
	// ReplacedBy is the rule that took the rule's place.
	ReplacedBy RuleID `json:"replaced_by,omitempty"`
	// Literal is the header name, package or other literal a term stands for.
	Literal string `json:"literal,omitempty"`
}

// CheckerReviewKind is the kind of the history entry that records a review of
// a checker code artifact: entity checker:<name>, the reviewer in who, and the
// artifact's digest in reviewed, which it must hold.
const CheckerReviewKind = "checker-review"

// DocsKind is the kind of the history entry that records a yes to the fields a
// docs profile leaves out: entity docs:<profile>, with the digest of that set in
// changed, under the field omissions. In a rulebook's history it holds the
// status active, the acceptance in force, as every line there holds a status.
const DocsKind = "docs"

// HistoryEntry is one line of history.jsonl. The file is append-only, and
// each entry names the one before it on its branch.
type HistoryEntry struct {
	// Format is the format version the line is written in.
	Format int `json:"format"`
	// Number is the sequence number. Decides: the reader orders entries by it.
	Number int `json:"number"`
	// Previous is the digest of the entry before it on its branch. The first
	// entry has none. Decides: the chain is checked by it.
	Previous Digest `json:"previous,omitempty"`
	// Kind is what the command did, as a slug such as promote. Display only.
	Kind string `json:"kind"`
	// Entity is the entity kind and its key, such as rule:store.schemas.2.
	// Decides.
	Entity string `json:"entity"`
	// Before is the entity's lifecycle fields before the change; nil when the
	// entity is new. Decides.
	Before *Lifecycle `json:"before,omitempty"`
	// After is the entity's lifecycle fields after the change; none on
	// an entry that changes no lifecycle, as a review's. Decides.
	After Lifecycle `json:"after,omitzero"`
	// Who made the change. Display only.
	Who string `json:"who"`
	// When it was made, as UTC text to the second. Display only.
	When string `json:"when"`
	// Plan is the digest of the plan the yes accepted. Decides: the guard
	// recomputes it.
	Plan Digest `json:"plan"`
	// Command is the command the yes agreed to, as a person types it and
	// without --apply; "" on a line written before it was recorded. Decides:
	// the command that made the line, kept to recompute Plan (arch.ports.19).
	Command string `json:"command,omitempty"`
	// Decision is the slug of the decision the entry records, when the
	// command takes one. Decides.
	Decision string `json:"decision,omitempty"`
	// Reverts is the digest of the entry an undo takes back, as Previous names
	// one; empty for any other entry. Decides: the next undo skips an entry that
	// an undo names and agrees with.
	Reverts Digest `json:"reverts,omitempty"`
	// Statements is the digest of each rule's statement, by rule id, as the
	// conversion wrote it: only a migrate entry holds it, and an empty map is
	// a migrate of a rulebook with no rule. Decides: the prose
	// lint holds a migrated rule whose statement still has its digest.
	Statements map[RuleID]Digest `json:"statements,omitempty"`
	// Changed are the fields the change moved that Before and After do not
	// hold, each with its digests. Decides.
	Changed []FieldChange `json:"changed,omitempty"`
	// Restarts is the digest of the last entry of the history a restart
	// replaced; only a restart entry, the first of its file, holds it. The
	// private copy of the old history proves its continuity by it, and nothing
	// else of the old history is recorded. Decides: the gate accepts the
	// restart over a merge base whose last entry has it.
	Restarts Digest `json:"restarts,omitempty"`
	// Tree is the digest of the book's files at a restart, history.jsonl left
	// out; only a restart entry holds it. Decides.
	Tree Digest `json:"tree,omitempty"`
	// IDsLock is the digest of ids.lock at a restart, which the restart keeps
	// as it is; only a restart entry holds it. Decides.
	IDsLock Digest `json:"ids_lock,omitempty"`
	// Engine is the version of the engine that made a restart. Display only.
	Engine string `json:"engine,omitempty"`
	// Reason is why a restart was made, in the maintainer's words. Display
	// only.
	Reason string `json:"reason,omitempty"`
	// Reviewed is the digest of the checker code artifact a review is of, as
	// the bundle's checker code lists it; only a checker-review entry holds
	// it, and it must.
	// Decides: a review counts for the artifact at this digest and no other,
	// so a changed artifact needs a review of its own.
	Reviewed Digest `json:"reviewed,omitempty"`
	// Digest is the canonical digest of the line as it was read, the one the
	// next line and an undo name it by. The reader sets it; it is no part of the
	// line, so it is never written.
	Digest Digest `json:"-"`
}

// RestartHistory is the request of history restart: history.jsonl begins again
// at one restart entry that names the last entry it replaces, on a reason and
// a decision, so a book's history goes public with none of the old lines.
type RestartHistory struct {
	// Reason says why the history begins again, on one line.
	Reason string
	// Why is the decision the restart stands on.
	Why Why
	// Files are the paths the plan writes to: the history, and the decisions
	// when the decision is new.
	Files PlanFiles
}

// FieldChange is one field of an entity that the lifecycle does not hold, as a
// history entry says it moved: its name in the table, and the digest of its
// value before and after. Before is "" for an entity that is new.
type FieldChange struct {
	Field  string `json:"field"`
	Before Digest `json:"before,omitempty"`
	After  Digest `json:"after,omitempty"`
}

// Match is what one of several pattern texts leaves out of a repository's
// files. Unwritable says that the text cannot be written so that it is matched
// as asked: nothing is known of it, and Files is empty.
type Match struct {
	Files      []string
	Unwritable bool
}
