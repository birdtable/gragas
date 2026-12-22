package model

// Vocabulary is what a rulebook's tables say a tag can be. Nothing in it is
// written in the files of format v3, so no schema describes it. Every name in
// it is the rulebook's own data (decides).
type Vocabulary struct {
	// Dimensions are the ways a tag says what a thing is, in id order.
	Dimensions []Dimension
	// Tags are the values of the dimensions, in id order.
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
	// Implies are the tags a thing that holds this one holds too, in id order.
	Implies []string
}
