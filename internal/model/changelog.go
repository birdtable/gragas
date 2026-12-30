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
	// by its tool, target and key. Decides: whether an upgrade's plan shows the
	// entry.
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
	// OnTrial are the rules this release shipped on trial. Decides: how many
	// releases a rule has been on trial in.
	OnTrial []RuleID
	// Code is the checker code this release lists. Decides: a consumer
	// accepts fetched code by its digest. The reviewers are not held.
	Code []ListedChecker
}

// ListedChecker is one artifact of checker code as a release lists it.
type ListedChecker struct {
	// Name is the artifact's name. Decides: it is found by it.
	Name string
	// Publisher is who publishes it. Decides: whose code it is taken as.
	Publisher string
	// Tool is the tool it is for. Display only.
	Tool string
	// Licence is its licence, "" for none given. Display only.
	Licence string
	// Digest is the digest of its files. Decides: a consumer accepts fetched
	// code by it.
	Digest string
	// TestsPresent says its declaration names its tests. Display only here.
	TestsPresent bool
	// ByReference says it is a parent's or an import's. Decides: it is listed as
	// that rulebook's, at the digest its release gives, and never as this one's.
	ByReference bool
	// From is the rulebook it is from, by name, "" for the release's own and
	// where the release doesn't name it. Display only.
	From string
}

// Changelog is the changelog of a rulebook across releases.
type Changelog struct {
	// Rulebook is the rulebook's slug.
	Rulebook string
	// Releases are the releases, newest first.
	Releases []ChangelogRelease
}
