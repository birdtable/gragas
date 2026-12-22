package model

// Vocabulary is what a rulebook's tables say a tag can be. Nothing in it is
// written in the files of format v3, so no schema describes it. Every name in
// it is the rulebook's own data (decides).
type Vocabulary struct {
	// Dimensions are the ways a tag says what a thing is, in id order.
	Dimensions []Dimension
	// Tags are the values of the dimensions, by position and then id; one with
	// no position comes after those with one.
	Tags []VocabularyTag
	// RuleFileDimensions are the dimensions whose tag names a rule's folder and
	// file, in order.
	RuleFileDimensions []string
}

// Dimension is one way a tag says what a thing is.
type Dimension struct {
	ID          string
	Description string
	// WhenMissing is what happens when a package has no tag of the dimension.
	WhenMissing string
}

// VocabularyTag is one value of a dimension.
type VocabularyTag struct {
	ID          string
	Dimension   string
	Description string
	// Name is what the tag is called; empty when its description names it.
	Name string
	// Implies are the tags a thing that holds this one holds too, in id order.
	Implies []string
}

// Title is what the tag is called: its name, or its description when it has
// none.
func (t VocabularyTag) Title() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Description
}
