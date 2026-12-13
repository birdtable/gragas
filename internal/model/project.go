package model

import (
	"slices"
	"strings"
)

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
	// Files are every file of the resolved release by its path and digest, as
	// computed when it was fetched: the bundle, each plugin's wasm, the
	// presets, pairs and checker files. A file read later is held to its digest.
	Files []Digested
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

// AgentOptIn is the lock's agent opt-in: the folders allowed, the reviewer
// format and the hook files, or none when there is no lock.
func (l *ProjectLock) AgentOptIn() LockAgents {
	if l == nil {
		return LockAgents{}
	}
	return l.Agents
}

// LockRelease is the release a lock resolved.
type LockRelease struct {
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Version is the release, a semantic version written whole with no v.
	Version string
	// Format is the rulebook format the release is written in, the bundle's
	// top-level format member; 0 until a bundle states one.
	Format int
	// Contract is the contract version, major.minor, the release's bundle
	// states.
	Contract string
	// Commit is the commit the release's tag named when it was fetched, the
	// full object name; "" for a release read from a folder, which has none.
	// A tag that names another commit later is a warning, since the content
	// hash is what holds the release.
	Commit string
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
	// Hooks name, for an allowed folder, the file its agent's hook line goes
	// in: at most one for each folder, none when the lock names none.
	Hooks []LockAgentHook
}

// LockAgentHook is the file an allowed agent folder's hook line goes in, the
// one file a check of the project reads for that line.
type LockAgentHook struct {
	// Folder is the allowed agent folder the row is for, as Folders writes it.
	Folder string
	// File is the file, relative to the project root and inside Folder.
	File string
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
	// LastFetch is the latest day a withdrawn list below was read,
	// YYYY-MM-DD; "" when never. It is what status tells; the age of one
	// list is its own Read (For).
	LastFetch string
	// Withdrawn is each source's withdrawn list as of the last read of it,
	// sorted by source. The file holds one list per rulebook it was read
	// from, so a list read from one never speaks for another (format 2).
	Withdrawn []WithdrawnList
}

// WithdrawnList is the releases one rulebook's withdrawn list named when this
// machine last read it.
type WithdrawnList struct {
	// Source is the rulebook's source the list was read at.
	Source string
	// Read is the day the list was read live, YYYY-MM-DD.
	Read string
	// Releases are the release versions the list withdraws.
	Releases []string
	// Archived is the rulebook's archive as the list named it, or nil when
	// no read of it named one. Once recorded it is kept: a list that drops
	// it is refused (release.ReadWithdrawn). Decides: a project pinned to a
	// release of the rulebook is warned that it is archived.
	Archived *StateArchive
}

// StateArchive is a rulebook's archive as its withdrawn list, read unsigned,
// names it: the successor its maintainer names and the day. Both are display
// only: that the list names an archive is what decides.
type StateArchive struct {
	// Successor is the rulebook the list names to switch to. Display only.
	Successor string
	// Date is the day it was archived, YYYY-MM-DD. Display only.
	Date string
}

// For is s as the list of source speaks: the last fetch is the day that list
// was read, and the releases are its releases, in one row. A source the file
// holds no list of is a file with no fetch and none withdrawn, so its reader
// reads the list live.
func (s ProjectState) For(source string) ProjectState {
	out := ProjectState{Format: s.Format, Tools: s.Tools}
	for _, l := range s.Withdrawn {
		if l.Source == source {
			out.LastFetch, out.Withdrawn = l.Read, []WithdrawnList{l}
		}
	}
	return out
}

// Releases are the releases source's list withdrew when it was last read,
// none for a source the file holds no list of.
func (s ProjectState) Releases(source string) []string {
	return s.List(source).Releases
}

// List is the list of source as it was last read, the zero list for a
// source the file holds no list of.
func (s ProjectState) List(source string) WithdrawnList {
	for _, l := range s.Withdrawn {
		if l.Source == source {
			return l
		}
	}
	return WithdrawnList{}
}

// Read is s with the list of source made the releases and the archive read
// on day: the list of another source stays, the rows are sorted by source,
// and the last fetch is the latest day any of them was read.
func (s ProjectState) Read(source, day string, releases []string, archived *StateArchive) ProjectState {
	rows := make([]WithdrawnList, 0, len(s.Withdrawn)+1)
	for _, l := range s.Withdrawn {
		if l.Source != source {
			rows = append(rows, l)
		}
	}
	rows = append(rows, WithdrawnList{Source: source, Read: day, Releases: releases, Archived: archived})
	slices.SortFunc(rows, func(a, b WithdrawnList) int { return strings.Compare(a.Source, b.Source) })
	s.Withdrawn = rows
	for _, l := range rows {
		if l.Read > s.LastFetch {
			s.LastFetch = l.Read
		}
	}
	return s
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
