package model

// The files a project keeps beside its pin (architecture 7.2, spec 16.3 to
// 16.7): the lock, the state file, a package's manifest, the waivers and the
// baselines. internal/core/project reads and renders each; every one carries
// its own format, a whole number its reader is held to.

// ProjectLock is a project's lock (.gragas/lock.yaml, spec 16.3): what a yes
// decided and what the release fixed, committed beside the pin (S66). It
// pins no engine: the engine minimum is part of the release's tested set
// (D32 superseded).
type ProjectLock struct {
	// Format is the lock file's own version.
	Format int
	// Release is the exact release resolved, with its format and contract.
	Release LockRelease
	// BundleDigest is the digest of the resolved release's bundle.
	BundleDigest string
	// Presets are the presets the project imports, by digest as shipped.
	Presets []Digested
	// Copied are the presets copied into the project, by path and digest as
	// shipped, so an edit shows.
	Copied []Digested
	// Checkers are the artifacts the project's tools load, by digest and
	// publisher.
	Checkers []LockChecker
	// Adapters are the plugins used when the release was proven, by name and
	// version (adapters_used in release 1).
	Adapters []LockAdapter
	// Agents are the agent folders the project allowed and the reviewer
	// format chosen.
	Agents LockAgents
	// Renderings are the sums of every agent and review file written, by
	// path, so an edit shows.
	Renderings []Digested
	// Yes is every plan accepted, oldest first, written under accepted.
	Yes []LockYes
	// Provenance is the last upgrade or switch; nil when there was none.
	Provenance *LockProvenance
}

// ReleaseVersion is the release the lock holds, or "" when there is no lock.
func (l *ProjectLock) ReleaseVersion() string {
	if l == nil {
		return ""
	}
	return l.Release.Version
}

// CopiedPresets are the presets the lock holds as copied into the project,
// or none when there is no lock.
func (l *ProjectLock) CopiedPresets() []Digested {
	if l == nil {
		return nil
	}
	return l.Copied
}

// LockRelease is the release a lock resolved.
type LockRelease struct {
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Version is the release, a semantic version written whole with no v.
	Version string
	// Format is the rulebook format the release is written in.
	Format int
	// Contract is the contract version, major.minor.
	Contract string
}

// Digested is a thing the lock holds by name or path and digest: "sha256:"
// and 64 lowercase hex digits.
type Digested struct {
	// Name is the preset's name, or the file's path relative to the project
	// root, slash-separated.
	Name   string
	Digest string
}

// LockChecker is one artifact a tool loads.
type LockChecker struct {
	Name      string
	Digest    string
	Publisher string
}

// LockAdapter is one plugin a release was proven with.
type LockAdapter struct {
	Name    string
	Version string
}

// LockAgents is the opt-in of agent folders and the reviewer format.
type LockAgents struct {
	// Folders are the agent folders allowed, relative to the project root.
	Folders []string
	// Reviewer is the reviewer format chosen, "" when none is.
	Reviewer string
}

// LockYes is one plan accepted.
type LockYes struct {
	// Who accepted it: a person or team.
	Who string
	// When is the day, YYYY-MM-DD.
	When string
	// Plan is the plan's digest.
	Plan string
	// Command is the command whose plan it was.
	Command string
}

// LockProvenance is the last upgrade or switch.
type LockProvenance struct {
	From string
	To   string
	// When is the day, YYYY-MM-DD.
	When string
	// Map is the rule map used, or "preset diff".
	Map string
}

// ProjectState is a project's state file on one machine (.gragas/state.yaml, spec
// 16.4), kept out of version control.
type ProjectState struct {
	Format int
	// Tools are the tool versions last found on this machine.
	Tools []StateTool
	// LastFetch is the day releases and the withdrawn list were last read,
	// YYYY-MM-DD; "" when never.
	LastFetch string
	// Withdrawn is the withdrawn list as of the last fetch: release versions.
	Withdrawn []string
}

// StateTool is one tool's version as found, against the tested set.
type StateTool struct {
	Name    string
	Version string
	// Tested is whether the version is in the release's tested set.
	Tested bool
	// Step is the step of the locate order that held the tool (Found.Step):
	// settings, adapter or tools-file; "" when it is not recorded.
	Step string
}

// PackageManifest is a package's manifest (<package>/.gragas/manifest.yaml, spec
// 16.5): it narrows the pin's parts and kinds for the package, never widens
// them. The parser cannot hold that, as it has no pin: the project's load
// does.
type PackageManifest struct {
	Format int
	// Parts are the parts in play for the package, at least one.
	Parts []string
	// Kinds are the kinds the package declares; empty takes the pin's.
	Kinds []string
	// Name is an optional label for the here view; never in the report
	// unless the team turns it on.
	Name string
}

// WaiverKind is why a waiver stands.
type WaiverKind string

// The four kinds of waiver.
const (
	WaiverFalsePositive WaiverKind = "false-positive"
	WaiverPlannedFix    WaiverKind = "planned-fix"
	WaiverAcceptedRisk  WaiverKind = "accepted-risk"
	WaiverLegacy        WaiverKind = "legacy"
)

// WaiverKinds is every kind, in the order a refusal names them.
func WaiverKinds() []WaiverKind {
	return []WaiverKind{WaiverFalsePositive, WaiverPlannedFix, WaiverAcceptedRisk, WaiverLegacy}
}

// WaiverState is where a waiver is in its life.
type WaiverState string

// The four states of a waiver.
const (
	WaiverActive   WaiverState = "active"
	WaiverExpired  WaiverState = "expired"
	WaiverOrphaned WaiverState = "orphaned"
	WaiverClosed   WaiverState = "closed"
)

// WaiverStates is every state, in the order a refusal names them.
func WaiverStates() []WaiverState {
	return []WaiverState{WaiverActive, WaiverExpired, WaiverOrphaned, WaiverClosed}
}

// Waivers is a project's waivers file (.gragas/waivers.yaml). A project
// with no file has none.
type Waivers struct {
	Format  int
	Waivers []Waiver
}

// Waiver is one waived rule (spec 16.6).
type Waiver struct {
	// ID is stable, cited in the tool's suppression comment or entry.
	ID string
	// Rule is the rule id or alias waived.
	Rule string
	// Path is the file, folder or pattern it covers, relative to the
	// project root, slash-separated.
	Path string
	// Reason is one sentence.
	Reason string
	Kind   WaiverKind
	// Owner is a person or team.
	Owner string
	// Expiry is the day it expires, YYYY-MM-DD.
	Expiry string
	// Ticket is a tracker reference; "" when none.
	Ticket  string
	Created Stamp
	// Suppression is the exact text the tool needs; "" when none.
	Suppression string
	State       WaiverState
	// Closed is set exactly when State is closed.
	Closed *WaiverClosing
}

// Stamp is who did a thing, and on which day (YYYY-MM-DD); a file writes
// it as who and when.
type Stamp struct {
	By string
	On string
}

// WaiverWhy is why a waiver was closed.
type WaiverWhy string

// The reasons a waiver closes.
const (
	ClosedRedundant WaiverWhy = "redundant"
	ClosedOrphaned  WaiverWhy = "orphaned"
	ClosedByHand    WaiverWhy = "by-hand"
)

// WaiverWhys is every reason, in the order a refusal names them.
func WaiverWhys() []WaiverWhy { return []WaiverWhy{ClosedRedundant, ClosedOrphaned, ClosedByHand} }

// WaiverClosing is who closed a waiver, when, and why; the record stays.
type WaiverClosing struct {
	Stamp
	Why WaiverWhy
}

// Baselines is a project's baselines file (.gragas/baselines.yaml). A
// project with no file has none.
type Baselines struct {
	Format    int
	Baselines []Baseline
}

// Baseline is one rule's counted debt for one tool (spec 16.7).
type Baseline struct {
	ID string
	// Rule is the rule id whose debt is counted.
	Rule string
	// Tool is the tool whose findings are counted.
	Tool string
	// Count is the current count; it may only shrink.
	Count int
	// Owner is a person or team.
	Owner string
	// ZeroBy is the day the count must reach zero, YYYY-MM-DD.
	ZeroBy string
	// ToolFile is the tool's own baseline file, relative to the project root;
	// with one, this record only points at it and counts. "" when the tool
	// has none.
	ToolFile string
	Created  Stamp
	// Counted is who last counted, and when.
	Counted Stamp
}
