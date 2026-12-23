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
)

// StatusWarning is one warning, in a sentence.
type StatusWarning struct {
	Kind StatusWarningKind `json:"kind"`
	Msg  string            `json:"message"`
}
