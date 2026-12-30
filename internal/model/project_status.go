package model

// Told is a value a run may not have established: Value is null exactly when
// Reason says why (cli.output.9).
type Told struct {
	Value  *string `json:"value"`
	Reason string  `json:"reason,omitempty"`
}

// ProjectStatus is what applies to a project, and which versions are in play,
// read from its pin, the rulebook the pin names, and the files beside the
// pin.
type ProjectStatus struct {
	// Unreleased is the folder --try-rulebook read in the pinned release's place:
	// an answer that holds it is not of a release, and no gate may take it for
	// one. nil without the flag.
	Unreleased *UnreleasedRulebook `json:"unreleased_rulebook,omitempty"`
	// Pin is the pin's path, relative to the repository's root.
	Pin      string `json:"pin"`
	Rulebook string `json:"rulebook"`
	// Release is the release the pin follows; a folder of the repository is
	// none.
	Release Told     `json:"release"`
	Parts   []string `json:"parts"`
	Kinds   []string `json:"kinds"`
	// Groups are the rules that apply to the parts and kinds, one group a
	// standing that has a rule, in the order of Standings. A retired rule
	// applies to nothing and is in none.
	Groups []StatusGroup `json:"standings"`
	// Holds is how far the project holds those rules, as the last whole check
	// found it.
	Holds *StatusHolds `json:"holds,omitzero"`
	// Tools are the tools of the tested set and those the state file records,
	// by name.
	Tools []StatusTool `json:"tools"`
	// LastFetch is the day releases and the withdrawn list were last read.
	LastFetch Told `json:"last_fetch"`
	// Warnings are what is wrong with the pin as it stands.
	Warnings []StatusWarning `json:"warnings"`
	// ProjectChecks are the entries of the project's checks file, nil when it
	// has none.
	ProjectChecks []HeldRow `json:"project_checks,omitzero"`
	// NotChecked is each thing this machine could not check, in a sentence.
	NotChecked []string `json:"not_checked"`
	// RulesLeft counts the rules check would leave unchecked and end no run
	// for; NotChecked names them.
	RulesLeft StatusLeft `json:"rules_not_checked,omitzero"`
}

// StatusLeft is check's two numbers of rules that nothing checks, never summed:
// for want of a plugin in the release, and not for the project's parts.
type StatusLeft struct {
	NoPlugin       int `json:"no_plugin,omitempty"`
	NoPluginMust   int `json:"no_plugin_must,omitempty"`
	OtherParts     int `json:"other_parts,omitempty"`
	OtherPartsMust int `json:"other_parts_must,omitempty"`
}

// StatusHolds is the four counts of the last whole check, or why there are
// none. Exactly one of the two is set.
type StatusHolds struct {
	Counts *HoldsCounts `json:"counts,omitzero"`
	Reason string       `json:"reason,omitzero"`
}

// HoldsCounts add up to the rules that apply: those a tool holds, holds in
// part, a reader judges, and those nothing holds, each with why.
type HoldsCounts struct {
	Held   int          `json:"held"`
	Half   int          `json:"half"`
	Reader int          `json:"reader"`
	Open   []StatusOpen `json:"open"`
	// LeftOut are the rules left out with no last day, counted above by what
	// holds them elsewhere, or not at all where the whole project leaves them
	// out.
	LeftOut []LeftOutRule `json:"left_out"`
}

// StatusOpen is a rule nothing holds, with why.
type StatusOpen struct {
	Rule RuleID `json:"rule"`
	Why  string `json:"why"`
}

// StatusGroup is the applying rules of one standing.
type StatusGroup struct {
	Standing Standing     `json:"standing"`
	Rules    []StatusRule `json:"rules"`
}

// StatusRule is one applying rule: its id, its marks, and its statement.
type StatusRule struct {
	ID        RuleID `json:"id"`
	Marks     []Mark `json:"marks"`
	Statement string `json:"statement"`
}

// StatusTool is one tool's versions: those the release was proven on, and the
// one last found on this machine.
type StatusTool struct {
	Name   string   `json:"name"`
	Tested []string `json:"tested"`
	Found  Told     `json:"found"`
	// InTested is whether the found version is one of the tested ones; null
	// when none is found, as Found's reason says.
	InTested *bool `json:"in_tested_set"`
}

// StatusWarningKind is what a warning of status is about.
type StatusWarningKind string

// The kinds of warning.
const (
	WarnArchived     StatusWarningKind = "archived"
	WarnWithdrawn    StatusWarningKind = "withdrawn"
	WarnEngine       StatusWarningKind = "engine"
	WarnLockMismatch StatusWarningKind = "lock"
	// WarnPublisher is a check of the release by a publisher the pin does not
	// name.
	WarnPublisher StatusWarningKind = "publisher"
	// WarnPackage is an installed package, at the place the lock names, that
	// is not the release the lock records, or nothing at that place.
	WarnPackage StatusWarningKind = "package"
)

// StatusWarning is one warning, in a sentence.
type StatusWarning struct {
	Kind StatusWarningKind `json:"kind"`
	Msg  string            `json:"message"`
}

// UnreleasedRulebook is what a document says of a --try-rulebook run.
type UnreleasedRulebook struct {
	// Folder is the folder as typed, a listed name masked and a path that
	// holds a login not shown.
	Folder string `json:"folder"`
	// Project is the project's folder, shown as Folder is, and FolderPin says
	// that its pin names a folder. A listing's first line says both, and the
	// document holds neither.
	Project   string `json:"-"`
	FolderPin bool   `json:"-"`
}
