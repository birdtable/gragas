package model

// What explain and tools say in a project: a config line, a tool's rule or a
// path, by how the project's effective config stands against the release its
// lock names (docs/spec.md 17.4). Types only (A4); the core builds them and
// the commands draw them.

// ExplainSubject is what an explain in a project was asked about.
type ExplainSubject string

// The kinds of subject.
const (
	// SubjectEntry is a config line, named by its tool and its entry key.
	SubjectEntry ExplainSubject = "entry"
	// SubjectRule is a rule, by its id or an alias it had.
	SubjectRule ExplainSubject = "rule"
	// SubjectPath is a path of the project: the rules scoped to it.
	SubjectPath ExplainSubject = "path"
)

// ObservedEntry is one observation in a project with what names it: the tool
// entry, the rules that hold it, and the sentence that says it. Display only,
// but for the Word, which is link.Observe's.
type ObservedEntry struct {
	// Tool, Target and Key name the tool entry.
	Tool   string     `json:"tool"`
	Target TargetType `json:"target"`
	Key    string     `json:"key"`
	// Word is the observation, "" where none could be established and Reason
	// says why.
	Word   ObservationWord `json:"word,omitempty"`
	Reason string          `json:"reason,omitempty"`
	// Rules are the rules of the release that hold the entry, none for an
	// unmapped one.
	Rules []RuleID `json:"rules"`
	// Provenance is the layer and the decision the entry stands on.
	Provenance Provenance `json:"provenance"`
	// Text is the sentence of an unmapped entry, which names the tool. "" for
	// the other words.
	Text string `json:"text,omitempty"`
	// Elsewhere names, a line each, the packages where the entry stands
	// otherwise than in the one answered for.
	Elsewhere []string `json:"elsewhere,omitempty"`
	// Except says, a line each, where the entry does not hold as written.
	Except []string `json:"except,omitempty"`
	// Suppress is the tool's own comment that switches the entry off at one
	// place, with the waiver's id left to fill in; "" where the tool has none.
	Suppress string `json:"suppress,omitempty"`
	// Takes are the places of the pin the entry takes a name or a value from.
	Takes []string `json:"takes,omitempty"`
	// Page and Explorer are the links of the first rule where the identity
	// gives a base address, "" otherwise (S72).
	Page     string `json:"page,omitempty"`
	Explorer string `json:"explorer,omitempty"`
}

// NotRead is a tool whose effective config could not be read, with the reason.
type NotRead struct {
	Tool string `json:"tool"`
	Why  string `json:"why"`
}

// ProjectExplained is the answer to one explain in a project.
type ProjectExplained struct {
	// Unreleased is the folder --try-rulebook read in the pinned release's place:
	// an answer that holds it is not of a release, and no gate may take it for
	// one. nil without the flag.
	Unreleased *UnreleasedRulebook `json:"unreleased_rulebook,omitempty"`
	// Asked is what was typed.
	Asked string `json:"asked"`
	// Subject is what it was taken to be.
	Subject ExplainSubject `json:"subject"`
	// Release is the version of the release the lock names, which every
	// observation is made against: a pin bumped past it changes nothing here
	// (S14).
	Release string `json:"release"`
	// Rule is the id the rule has now, for a rule subject asked by an old
	// alias; "" otherwise.
	Rule RuleID `json:"rule,omitempty"`
	// Unit is the folder whose configs are answered for, in a project of more
	// than one package; "" otherwise.
	Unit string `json:"unit,omitempty"`
	// Observations are the answer, in the preset's order.
	Observations []ObservedEntry `json:"observations"`
	// NotRead are the tools whose config was not read, so what is said of
	// their entries is not said.
	NotRead []NotRead `json:"not_read,omitempty"`
	// Rules are, for a path, every rule that applies to it by the pin's parts
	// and kinds, enforced or not, each with how it is held. Empty for another
	// subject, and for a path no part covers.
	Rules []PathRule `json:"rules"`
	// Undecided are, for a path, the rules that turn on a kind where none is
	// named there, so whether they apply is not known.
	Undecided []RuleID `json:"undecided,omitempty"`
	// NoProject says, for a path, why a folder above it that holds a pin is no
	// project of its own, so this project answers; "" where there is none. For
	// the listing alone.
	NoProject string `json:"-"`
	// Layers name, for a path, each package whose line of take or skip decides
	// a rule there. For the listing alone.
	Layers []string `json:"-"`
	// SourceUnasked says that the release was read from the installed package and
	// its source was not asked for it; "" for a fetched one. For the listing
	// alone.
	SourceUnasked string `json:"-"`
	// Says is, for a rule, what the release says of it and one example pair,
	// whether a tool holds the rule or not. Nil for another subject.
	Says *RuleText `json:"says,omitempty"`
	// Base are, for a rule of a release over a base, the rulebook it comes
	// from and what each rulebook on the way changed of it, the lowest first.
	Base []string `json:"base,omitempty"`
	// LeftOut says which rulebook on the way left out the rule asked for and
	// why; "" where none did.
	LeftOut string `json:"left_out,omitempty"`
	// Places are what the pin's places leave of the rules named above: one
	// sentence for each that is not held somewhere, held everywhere for want of
	// a name, or waiting.
	Places []string `json:"places,omitempty"`
	// Changes are what the pin's lines of change say of the rules named above,
	// one sentence a rule.
	Changes []string `json:"changes,omitempty"`
	// Levels are, for the rules named above, each line of level that says how
	// loud one is, one sentence a line and a rule.
	Levels []string `json:"levels,omitempty"`
}

// RuleText is what a release says of one rule. Display only.
type RuleText struct {
	Rule RuleID `json:"rule"`
	// Statement is what the rule says in the project.
	Statement string `json:"statement"`
	// Rulebook is what the rulebook says where the project's own words stand
	// instead, nil for a rule the project words nothing of.
	Rulebook *RulebookWords `json:"rulebook,omitempty"`
	// Status is the rule's status in the release.
	Status string `json:"status"`
	// NoTool is why no tool can judge the rule, "" where the release does not
	// say.
	NoTool string `json:"no_tool,omitempty"`
	// Reasoning is why the rule is there, nil for a rule the release's own
	// book does not hold.
	Reasoning *Reasoning `json:"reasoning,omitempty"`
	// HeldBy are the tools that hold the rule and the entry keys each holds
	// it by; none when no tool holds it.
	HeldBy []HeldBy `json:"held_by"`
	// ProjectChecks are the project's own checks of the rule.
	ProjectChecks []HeldRow `json:"project_checks,omitzero"`
	// Pair is the first whole example pair the rule lists, nil for none, and
	// NoPair then says why.
	Pair   *RulePair `json:"pair,omitempty"`
	NoPair string    `json:"no_pair,omitempty"`
}

// RulePair is one example pair of a rule, as its files hold it. Display only.
type RulePair struct {
	Number int      `json:"number"`
	Good   PairText `json:"good"`
	Bad    PairText `json:"bad"`
	// Installed is the folder of the installed build the files were read from,
	// relative to the project's root; "" when they were read from the copy of
	// the rulebook the project was read at.
	Installed string `json:"installed,omitempty"`
}

// PairText is one file of an example pair: its path in the release and its
// text, as committed. Display only.
type PairText struct {
	File string `json:"file"`
	Text string `json:"text"`
}

// PathRule is a rule that applies to a path, and how it is held.
type PathRule struct {
	Rule RuleID `json:"rule"`
	// Statement is what the rule says in the project. Display only.
	Statement string `json:"statement"`
	// Rulebook is as a RuleText's, with the statement alone.
	Rulebook *RulebookWords `json:"rulebook,omitempty"`
	// Status is the rule's status in the release: proposed, trial or active.
	Status string `json:"status"`
	// HeldBy are the tools that hold the rule and the entry keys each holds
	// it by; none when no tool holds it.
	HeldBy []HeldBy `json:"held_by"`
	// ProjectChecks are the project's own checks of the rule.
	ProjectChecks []HeldRow `json:"project_checks,omitzero"`
}

// RulebookWords are what the rulebook says of a rule where the project's own
// words stand instead. What the project doesn't replace is left out.
type RulebookWords struct {
	Statement string     `json:"statement,omitempty"`
	Reasoning *Reasoning `json:"reasoning,omitempty"`
	// Examples are the rulebook's example files the project's stand for, by
	// their paths in the release, and Stay those it has in other languages,
	// which the project's replace nothing of.
	Examples *PinExamples `json:"examples,omitempty"`
	Stay     []string     `json:"stay,omitempty"`
}

// HeldBy is a tool and the entry keys of it that hold a rule.
type HeldBy struct {
	Tool string   `json:"tool"`
	Keys []string `json:"keys"`
}

// ProjectTool is one tool of a project: its config files and the observation
// of each entry, the entries no rule explains among them.
type ProjectTool struct {
	Tool string `json:"tool"`
	// Files are the config files the tool's effective config is read from.
	Files []string `json:"files"`
	// Observations are the entries of the release's preset and then the
	// config's own that no rule explains.
	Observations []ObservedEntry `json:"observations"`
	// Unknown is why the config could not be read, "" where it was.
	Unknown string `json:"unknown,omitempty"`
}

// ProjectTools is the tools of a project, against the release its lock names.
type ProjectTools struct {
	Release string        `json:"release"`
	Tools   []ProjectTool `json:"tools"`
}
