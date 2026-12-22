package model

// ChangeKind is how a changelog entry's entity changed, the closed set the
// contract's changelog entry names.
type ChangeKind string

// The kinds of change an entry carries.
const (
	ChangeAdded     ChangeKind = "added"
	ChangeChanged   ChangeKind = "changed"
	ChangeWeakened  ChangeKind = "weakened"
	ChangeTightened ChangeKind = "tightened"
	ChangeRetired   ChangeKind = "retired"
	ChangeRestored  ChangeKind = "restored"
	ChangeReplaced  ChangeKind = "replaced"
)

// ChangelogEntry is one change of one release, with what a project does about
// it (docs/spec.md S11, S75).
type ChangelogEntry struct {
	// Release is the version the entry shipped in. Display only.
	Release string `json:"release"`
	// Entity is what changed: a rule's id, or a binding or preset entry named
	// by its tool, target and key. Display only.
	Entity string `json:"entity"`
	// Change is how it changed. Display only.
	Change ChangeKind `json:"change"`
	// Sentence is the plain sentence beside the change kind (S75). Display
	// only.
	Sentence string `json:"sentence,omitempty"`
	// ConsumerAction is what a project does about the change, a phrase from
	// the closed table. Display only.
	ConsumerAction string `json:"consumer_action,omitempty"`
	// Remedy is the way out of the change, "" for none. Display only.
	Remedy string `json:"remedy,omitempty"`
	// Diff is the link to the change's diff, "" for none. Display only.
	Diff string `json:"diff,omitempty"`
}

// ChangelogRelease is one release's entries.
type ChangelogRelease struct {
	// Version is the release's. Decides: an upgrade's plan shows the entries of
	// each release after the one the lock holds.
	Version string
	// Date is the day of the release. Display only.
	Date string
	// Bump is the release's bump kind, "" where the engine has none.
	Bump string
	// Note is the release note in plain words (S75). Display only.
	Note string
	// Entries are the release's entries, in the order they were computed.
	Entries []ChangelogEntry
}

// Changelog is the changelog of a rulebook across releases.
type Changelog struct {
	// Rulebook is the rulebook's slug.
	Rulebook string
	// Releases are the releases, newest first.
	Releases []ChangelogRelease
}
