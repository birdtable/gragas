package model

// What init offers when it asks which parts a project follows, and what its
// summary says of the choice: the rows of the picker and the counts of rules.

// A PartChoice is one part in the picker.
type PartChoice struct {
	// Slug and Name are the part's.
	Slug, Name string
	// On says the part is ticked.
	On bool
	// Always says no answer takes the part off: it is in the base layer.
	Always bool
}

// A LayerChoice is one layer of the picker, with its parts in order.
type LayerChoice struct {
	// Slug and Name are the layer's.
	Slug, Name string
	Parts      []PartChoice
}

// Counts is what the summary says of a choice.
type Counts struct {
	// Apply is the rules that apply to the project.
	Apply int
	// Tool is the ones a tool holds, and Review the ones only review text holds.
	Tool, Review int
}
