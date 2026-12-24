package model

// WiringKind is what one printed wiring line is for.
type WiringKind string

// The kinds of a project's wiring line, a closed set (S39, S66).
const (
	// WiringImport is the reference a tool's own config gets to the preset.
	WiringImport WiringKind = "import"
	// WiringInstall is the line that installs a tool.
	WiringInstall WiringKind = "install"
	// WiringSetting points a tool that cannot extend at a file init placed.
	WiringSetting WiringKind = "setting"
	// WiringRun is how a person runs a tool whose plugin says it apart.
	WiringRun WiringKind = "run"
	// WiringHook is a line a hook runs.
	WiringHook WiringKind = "hook"
	// WiringCI is the step the CI runs.
	WiringCI WiringKind = "ci"
	// WiringPointer is the one line AGENTS.md carries to point at the rules.
	WiringPointer WiringKind = "pointer"
	// WiringIgnore is a line that keeps the state file, or the recorded runs, out of git.
	WiringIgnore WiringKind = "ignore"
)

// WiringKinds is the closed set, in the order the lines are printed.
func WiringKinds() []WiringKind {
	return []WiringKind{WiringImport, WiringSetting, WiringInstall, WiringRun, WiringHook, WiringCI, WiringPointer, WiringIgnore}
}

// The tiers a hook line is for. A tier this set does not name gets no line.
const (
	// TierPreCommit is git's pre-commit hook.
	TierPreCommit = "pre-commit"
	// TierPrePush is git's pre-push hook.
	TierPrePush = "pre-push"
)

// WiringTiers is the closed set of hook tiers, in the order printed.
func WiringTiers() []string { return []string{TierPreCommit, TierPrePush} }

// WiringLine is one line init prints for a person to add. It is printed and
// never written.
type WiringLine struct {
	// Kind is what the line is for.
	Kind WiringKind `json:"kind"`
	// Tool is the tool a line is for, "" for a line that is gragas's own.
	Tool string `json:"tool,omitempty"`
	// Tier is the hook tier of a hook line, "" for any other.
	Tier string `json:"tier,omitempty"`
	// Text is the line, as made by the line library's builder: what is pasted
	// or added as written.
	Text string `json:"text"`
	// Where is the place the line goes, in words a person can find: a file, a
	// hook, or a place in a config as a JSON pointer.
	Where string `json:"where"`
	// Files are the project's files, relative to the folder that holds
	// .gragas/, that a check of the project reads for this line alone: the
	// line is present when one of them holds it. None where gragas names no
	// file the line goes in, and then no check reads for it.
	Files []string `json:"files,omitempty"`
	// Optional says that the line is offered and that no check of the project
	// reads for it.
	Optional bool `json:"optional,omitempty"`
}

// WiringSeen is one line of the wiring a check of the project read for: the
// line, the file it was read in, and whether that file holds it.
type WiringSeen struct {
	// Line is the line as the wiring prints it.
	Line string `json:"line"`
	// File is the file it was read in, relative to the repository's root.
	File string `json:"file"`
	// Present says the file holds the line.
	Present bool `json:"present"`
}

// WiringRemoved is a place in a hook file that runs a command gragas has no
// more. init names it for a person to take out, and writes nothing. It holds
// nothing of the line but the command.
type WiringRemoved struct {
	// File is the hook file, relative to the project's folder.
	File string `json:"file"`
	// Line is the number of the line, from 1.
	Line int `json:"line"`
	// Command is the command that line runs and gragas has no more.
	Command string `json:"command"`
}

// ProjectWiringSchema is the schema number of ProjectWiring, the document
// the project form of init answers with under --json.
const ProjectWiringSchema = 1

// ProjectWiring is every line the project form of init prints, in one value:
// the lines a check of the project reads to say which are present.
type ProjectWiring struct {
	Schema int          `json:"schema"`
	Lines  []WiringLine `json:"lines"`
	// Without are the tools that were named and have no adapter on this host,
	// so that no import or install line was made for them.
	Without []string `json:"without,omitempty"`
	// Proposed say the parts the tracked files propose where --parts named none
	// and nobody could be asked: each part and what it was seen by.
	Proposed []string `json:"proposed,omitempty"`
	// Remove are the lines of an older init that the project's hooks still
	// hold.
	Remove []WiringRemoved `json:"remove,omitempty"`
}
