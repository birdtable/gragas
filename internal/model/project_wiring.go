package model

import "strings"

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
	// WiringEnv sets a variable in the shell that runs check.
	WiringEnv WiringKind = "env"
	// WiringHook is a line a hook runs.
	WiringHook WiringKind = "hook"
	// WiringCI is the step the CI runs.
	WiringCI WiringKind = "ci"
	// WiringPointer is the one line AGENTS.md carries to point at the rules.
	WiringPointer WiringKind = "pointer"
	// WiringIgnore is a line that keeps the state file, the holds file or the recorded runs out of git.
	WiringIgnore WiringKind = "ignore"
)

// WiringKinds is the closed set, in the order the lines are printed.
func WiringKinds() []WiringKind {
	return []WiringKind{WiringImport, WiringSetting, WiringInstall, WiringRun, WiringEnv, WiringHook, WiringCI, WiringPointer, WiringIgnore}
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

// WiringHow is how a line goes into its place.
type WiringHow string

// The ways a wiring line goes in, a closed set.
const (
	// WiringAsLine adds the text as a line of the file.
	WiringAsLine WiringHow = "line"
	// WiringAsHead adds the text as the very first line of the file.
	WiringAsHead WiringHow = "head"
	// WiringAsFirst adds the text as a line before every other command of the file, after a #! line.
	WiringAsFirst WiringHow = "first"
	// WiringAsImport adds the text among the imports at the top of a config that is a program.
	WiringAsImport WiringHow = "import"
	// WiringAsExported adds the text as an entry of the list such a config exports.
	WiringAsExported WiringHow = "exported"
	// WiringAsValue sets the value at a place in the file to the text.
	WiringAsValue WiringHow = "value"
	// WiringAsEntry adds the text as one entry of a list in the file.
	WiringAsEntry WiringHow = "entry"
	// WiringAsCommand is run once in a shell and goes in no file.
	WiringAsCommand WiringHow = "command"
	// WiringAsWords joins the words of the command line that runs the tool.
	WiringAsWords WiringHow = "words"
)

// WiringPlace is the place a wiring line goes. Where gragas cannot know the
// file, File is empty and Unknown says why; no file is guessed.
type WiringPlace struct {
	// How is how the text goes in.
	How WiringHow `json:"how"`
	// File is the file, relative to the project's folder; one at the root above
	// it begins with ../.
	File string `json:"file,omitempty"`
	// New says that the file is not there yet and that File is the name it gets.
	New bool `json:"new,omitempty"`
	// At is the place in the file: a JSON pointer for a value or a list, empty
	// for a line that may go anywhere.
	At string `json:"at,omitempty"`
	// Unknown says why no file is named.
	Unknown string `json:"unknown,omitempty"`
	// Executable says that File, which is not there yet, has to be made executable.
	Executable bool `json:"executable,omitempty"`
}

// Words is the place as a person reads it.
func (p WiringPlace) Words() string {
	if p.Unknown != "" {
		return "no file gragas can name: " + p.Unknown
	}
	out := ""
	switch p.How {
	case WiringAsCommand:
		return "a shell in the project, run once"
	case WiringAsWords:
		return "the words of the command line that runs the tool"
	case WiringAsLine:
		out = "a line of " + p.File
		if p.At != "" {
			out += " at " + p.At
		}
	case WiringAsHead:
		out = "the first line of " + p.File
	case WiringAsFirst:
		out = "a line of " + p.File + " before every command"
	case WiringAsImport:
		out = "a line among the imports at the top of " + p.File
	case WiringAsExported:
		out = "an entry of the list " + p.File + " exports"
	case WiringAsValue:
		out = "the value at " + p.At + " in " + p.File
	case WiringAsEntry:
		out = "an entry of the list at " + p.At + " in " + p.File
	}
	if p.New {
		out += ", which is not there yet"
	}
	if p.Executable {
		out += " and has to be executable"
	}
	if strings.HasPrefix(p.File, ".git/hooks/") {
		out += "; git does not read it where core.hooksPath names another folder, so put the line there then"
	}
	return out
}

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
	// Where is the place the line goes, in words a person can find, made from
	// Place and, where the line has one, a remark of its own.
	Where string `json:"where"`
	// Place is the same place as data, for a program that puts the line in.
	Place WiringPlace `json:"place"`
	// Optional says that the line is offered and that no check of the project
	// reads for it.
	Optional bool `json:"optional,omitempty"`
	// Was is the line this one takes the place of, nil but for a line that an
	// upgrade changes.
	Was *WiringLine `json:"was,omitempty"`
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

// WiringPlain is a CI file that runs gragas check without --ci, by the first line
// that does: every such line of the file is meant. init names it for a person to
// mend, and writes nothing. It holds nothing of the line.
type WiringPlain struct {
	// File is the CI file, relative to the repository's root.
	File string `json:"file"`
	// Line is the number of the first such line, from 1.
	Line int `json:"line"`
}

// WiringNoHook is a wired tool that no hook runs.
type WiringNoHook struct {
	Tool string `json:"tool"`
	Why  string `json:"why"`
}

// WiringFile is a file whole, made of the lines that go into it: one that is not there yet, or, with Instead, a CI file
// that is there and does not run the line. It is printed for a person to save and never written.
type WiringFile struct {
	File string `json:"file"`
	// Text is the whole file, "" where Unknown says why gragas makes none.
	Text       string `json:"text,omitempty"`
	Executable bool   `json:"executable,omitempty"`
	Unknown    string `json:"unknown,omitempty"`
	// Instead says the file is there: the job in Text, which is a whole workflow,
	// takes the place of the job there that runs gragas, if one does, and the
	// file's other jobs stay.
	Instead bool `json:"instead,omitempty"`
	// Approves says Text holds the digest that approves the lock's plugins, so
	// the text form says to look at them first.
	Approves bool `json:"-"`
}

// ProjectWiringSchema is the schema number of ProjectWiring, the document
// the project form of init answers with under --json.
const ProjectWiringSchema = 2

// ProjectWiring is every line the project form of init prints, in one value:
// the lines a check of the project reads to say which are present.
type ProjectWiring struct {
	Schema int          `json:"schema"`
	Lines  []WiringLine `json:"lines"`
	// From says which release's manifests the tools' lines were made from, and
	// that no plugin was run.
	From string `json:"from,omitempty"`
	// Without are the tools the release ships no adapter for, so that no
	// import or install line was made for them.
	Without []string `json:"without,omitempty"`
	// NoHook are the wired tools no hook line was made for, and why.
	NoHook []WiringNoHook `json:"no_hook,omitempty"`
	// NoPackageLine are the packages' configs that no line holds as their path
	// is written, so that none was made for them.
	NoPackageLine []string `json:"no_package_line,omitempty"`
	// Files are the files the lines name that are not there yet, each whole,
	// and the CI file that is there and does not run the line.
	Files []WiringFile `json:"files,omitempty"`
	// FromRules are the tools the rules of the parts and kinds chose, where
	// --tools named none.
	FromRules []string `json:"from_rules,omitempty"`
	// Proposed say the tags the tracked files propose where --tags named none
	// and nobody could be asked: each tag and what it was seen by.
	Proposed []string `json:"proposed,omitempty"`
	// Remove are the lines of an older init that the project's hooks still
	// hold.
	Remove []WiringRemoved `json:"remove,omitempty"`
	// Plain are the project's CI files that hold a call without --ci, each by its
	// first.
	Plain []WiringPlain `json:"plain,omitempty"`
	// Unjudged is why it is not known whether another CI file, or call, does.
	Unjudged []string `json:"unjudged,omitempty"`
	// Spoiled is the step to change where a CI file holds the line after a step that
	// spoils it and no CI file runs it: no workflow is among Files then.
	Spoiled string `json:"spoiled,omitempty"`
}
