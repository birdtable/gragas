package model

import (
	"slices"
	"strings"
)

// The files a project keeps beside its pin (architecture 7.2, spec 16.3 to
// 16.7): the lock, the state file, a package's manifest, the waivers and the
// baselines. internal/core/project reads and renders each; every one carries
// its own format, a whole number its reader is held to.

// ProjectState is a project's state file on one machine (.gragas/state.json, spec
// 16.4), kept out of version control.
type ProjectState struct {
	Format int `json:"format"`
	// Tools are the tool versions last found on this machine.
	Tools []StateTool `json:"tools,omitempty"`
	// LastFetch is the latest day a withdrawn list below was read,
	// YYYY-MM-DD; "" when never. It is what status tells; the age of one
	// list is its own Read (For).
	LastFetch string `json:"-"`
	// Withdrawn is each source's withdrawn list as of the last read of it,
	// sorted by source. The file holds one list per rulebook it was read
	// from, so a list read from one never speaks for another (format 2).
	Withdrawn []WithdrawnList `json:"withdrawn,omitempty"`
}

// WithdrawnList is the releases one rulebook's withdrawn list named when this
// machine last read it.
type WithdrawnList struct {
	// Source is the rulebook's source the list was read at.
	Source string `json:"source"`
	// Read is the day the list was read live, YYYY-MM-DD.
	Read string `json:"read"`
	// Releases are the release versions the list withdraws.
	Releases []string `json:"releases,omitempty"`
	// Archived is the rulebook's archive as the list named it, or nil when
	// no read of it named one. Once recorded it is kept: a list that drops
	// it is refused (release.ReadWithdrawn). Decides: a project pinned to a
	// release of the rulebook is warned that it is archived.
	Archived *StateArchive `json:"archived,omitzero"`
}

// StateArchive is a rulebook's archive as its withdrawn list, read unsigned,
// names it: the successor its maintainer names and the day. Both are display
// only: that the list names an archive is what decides.
type StateArchive struct {
	// Successor is the rulebook the list names to switch to. Display only.
	Successor string `json:"successor"`
	// Date is the day it was archived, YYYY-MM-DD. Display only.
	Date string `json:"date"`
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
	Name    string `json:"name"`
	Version string `json:"version"`
	// Tested is whether the version is in the release's tested set.
	Tested bool `json:"tested"`
	// Step is the step of the locate order that held the tool (Found.Step):
	// settings, adapter or tools-file; "" when it is not recorded.
	Step string `json:"step,omitzero"`
}

// PackageManifest is a package's manifest (<package>/.gragas/manifest.json, spec
// 16.5): it narrows the pin's parts and kinds for the package, never widens
// them. The parser cannot hold that, as it has no pin: the project's load
// does.
type PackageManifest struct {
	Format int `json:"format"`
	// Parts are the parts in play for the package, at least one.
	Parts []string `json:"parts"`
	// Kinds are the kinds the package declares; empty takes the pin's.
	Kinds []string `json:"kinds,omitempty"`
	// Name is an optional label for the here view; never in the report
	// unless the team turns it on.
	Name string `json:"name,omitzero"`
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

// Waivers is a project's waivers file (.gragas/waivers.jsonl). A project
// with no file has none.
type Waivers struct {
	Format  int      `json:"format"`
	Waivers []Waiver `json:"waivers"`
}

// Waiver is one waived rule (spec 16.6).
type Waiver struct {
	// ID is stable, cited in the tool's suppression comment or entry.
	ID string `json:"id"`
	// Rule is the rule id or alias waived.
	Rule string `json:"rule"`
	// Path is the file, folder or pattern it covers, relative to the
	// project root, slash-separated.
	Path string `json:"path"`
	// Reason is one sentence.
	Reason string     `json:"reason"`
	Kind   WaiverKind `json:"kind"`
	// Owner is a person or team.
	Owner string `json:"owner"`
	// Expiry is the day it expires, YYYY-MM-DD.
	Expiry string `json:"expiry"`
	// Ticket is a tracker reference; "" when none.
	Ticket  string `json:"ticket,omitzero"`
	Created Stamp  `json:"created"`
	// Suppression is the exact text the tool needs; "" when none.
	Suppression string      `json:"suppression,omitzero"`
	State       WaiverState `json:"state"`
	// Closed is set exactly when State is closed.
	Closed *WaiverClosing `json:"closed,omitzero"`
}

// Stamp is who did a thing, and on which day (YYYY-MM-DD); a file writes
// it as who and when.
type Stamp struct {
	By string `json:"who"`
	On string `json:"when"`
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
	Why WaiverWhy `json:"why"`
}

// Baselines is a project's baselines file (.gragas/baselines.json). A
// project with no file has none.
type Baselines struct {
	Format    int        `json:"format"`
	Baselines []Baseline `json:"baselines"`
}

// Baseline is one rule's counted debt for one tool (spec 16.7).
type Baseline struct {
	ID string `json:"id"`
	// Rule is the rule id whose debt is counted.
	Rule string `json:"rule"`
	// Tool is the tool whose findings are counted.
	Tool string `json:"tool"`
	// Count is the current count; it may only shrink.
	Count int `json:"count"`
	// Owner is a person or team.
	Owner string `json:"owner"`
	// ZeroBy is the day the count must reach zero, YYYY-MM-DD.
	ZeroBy string `json:"zero_by"`
	// ToolFile is the tool's own baseline file, relative to the project root;
	// with one, this record only points at it and counts. "" when the tool
	// has none.
	ToolFile string `json:"tool_file,omitzero"`
	Created  Stamp  `json:"created"`
	// Counted is who last counted, and when.
	Counted Stamp `json:"last_counted"`
}
