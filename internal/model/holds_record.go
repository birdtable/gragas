package model

// HoldsRecord is how far a project holds the rules that apply to it, as a
// whole check found it: what .gragas/holds.json says.
type HoldsRecord struct {
	// Format is the rulebook's, Rulebook and Version the pin's.
	Format   int
	Rulebook string
	Version  string
	// LockDigest and MadeOver are what the rules were judged by.
	LockDigest string
	MadeOver   []JudgedBy
	// Held, Half, Reader and Open add up to the rules that apply.
	Held, Half, Reader int
	Open               []OpenRuleRecord
	// ReaderBy splits Reader by whether a tool can judge the rule. Nil in a
	// record written before it was counted.
	ReaderBy *ReaderSplit
	// Required are the required rules in force among them, by whether each
	// can fail the project. Nil where that was not counted: the release's
	// proofs could not be read.
	Required *RequiredHolds
	Waivers  []WaivedRule
	LeftOut  []LeftOutRule
	Places   []FilledPlace
	// Unjudged are the other rulebooks with rules the check did not judge.
	Unjudged []UnjudgedRulebook
	// OwnUnexplained is how many of the project's own linter lines no rule
	// explains, in the configs of its root and its packages' folders, and Suppressed what it silences, by rule. Each is nil where
	// not counted, since something it counts was not looked at: 0 and an
	// empty list say none was found.
	OwnUnexplained *int
	Suppressed     []SuppressedRule
}

// UnjudgedRulebook is another rulebook with rules in force that no run of a
// project judges.
type UnjudgedRulebook struct {
	// Rulebook is its name and As what it is to the pinned one, a parent or an
	// import.
	Rulebook, As string
	// Rules is how many, 0 where that is not known, as its release could not
	// be read here: a rulebook with none is not listed.
	Rules int
}

// What an unjudged rulebook is to the pinned one.
const (
	UnjudgedParent = "parent"
	UnjudgedImport = "import"
)

// FilledPlace is a place the project filled, with what it named there.
type FilledPlace struct {
	Place  string
	Values []string
}

// JudgedBy is one project file the rules were judged by, with the digest of
// its bytes, empty for one that was not there.
type JudgedBy struct{ Path, Digest string }

// OpenRuleRecord is a rule no tool and no reader holds, with why in gragas's
// own words.
type OpenRuleRecord struct {
	Rule RuleID
	Why  string
}

// LeftOutRule is a rule the project leaves out with no last day, and where:
// "." for the whole project.
type LeftOutRule struct {
	Rule RuleID `json:"rule"`
	Path string `json:"path"`
	// Strength is the rule's, where status names it.
	Strength Strength `json:"strength,omitempty"`
	// Note says of the row, on the screen alone, which package's line it is or
	// where a package lifts it.
	Note string `json:"-"`
}

// WaivedRule is a live waiver: the rule, where, and until which day.
type WaivedRule struct{ Rule, Path, Until string }
