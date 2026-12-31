package model

// RuleGroup is what one rule file of an agent's harness holds: the rules in
// force that apply to files of the same part and tags and that no tool is
// proven to check.
type RuleGroup struct {
	// Rulebook and Part name whose rules these are, so two rulebooks or two
	// parts never share a file.
	Rulebook, Part string
	// Tags are the file tags the rules' scope asks for, one of which a file
	// holds, in order; none where it asks for none.
	Tags []string
	// Excluded are the file tags the scope leaves out, in order.
	Excluded []string
	// Patterns are the path patterns the file is attached by, in order: those
	// of every tag of Tags, or with no tag the folders of the packages that
	// have the part.
	Patterns []string
	Rules    []GroupRule
}

// GroupRule is one rule of a group: its id, its statement and the address of
// its page, empty where the rulebook publishes none.
type GroupRule struct{ ID, Statement, Page string }

// ReviewRule is a rule in force that a review holds, as the review file says it.
type ReviewRule struct {
	ID string
	// ToolChecked says a tool holds the rule too, so that only its question is
	// the reviewer's.
	ToolChecked bool
	// Words is the project's own sentence for the rule, on one line, "" where
	// it has none.
	Words     string
	Questions []ReviewQuestion
	// Pair is the example pair of the first question, nil where its files were
	// not read.
	Pair *RulePair
	// Files are the patterns of the rule's own files where they narrow the
	// changed files it is asked of, nil where it is asked of every one its
	// heading names.
	Files []string
}

// ReviewQuestion is one question a reviewer asks of a change for a rule, and
// when it applies, "" for always.
type ReviewQuestion struct {
	Question string
	When     string
}
