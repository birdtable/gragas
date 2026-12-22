package model

// IndexSubject is one subject of the agent index: a tag that rules in force for
// the project are filed under.
type IndexSubject struct {
	// Dimension is the tag's dimension and Tag its id, both empty for the rules
	// filed under no tag.
	Dimension, Tag string
	// Rules is how many rules of the subject apply, and Unchecked how many of
	// those no tool checks.
	Rules, Unchecked int
	// Open is each rule no tool checks as `id: statement`, in id order.
	Open []string
	// Guide is whether a document of the rulebook is filed under the tag.
	Guide bool
	// Repository is whether the counted rules are those that govern no source
	// file.
	Repository bool
}

// AgentFile is one file of an agent's harness: its path in the project, slash
// separated, and its text.
type AgentFile struct {
	Path, Text string
}
