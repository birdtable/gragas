package model

// Take is one line of the take member of the pin's rulebook entry: a rule, or
// every rule of a subject, that the project takes from the rulebook. It holds a
// Rule or a Subject, never both.
type Take struct {
	// Rule is the rule's id or alias.
	Rule string `json:"rule,omitzero"`
	// Subject is a tag of the rulebook's subject dimension, by its name.
	Subject string `json:"subject,omitzero"`
	// In are the folders it covers, relative to the project root,
	// slash-separated; nil for the whole project.
	In []string `json:"in,omitzero"`
	// Line is the line of the pin the element starts on.
	Line int `json:"-"`
	// Package is the folder of the package whose pin holds the line, and File
	// that pin, both "" for a line of the project's pin.
	Package string `json:"-"`
	File    string `json:"-"`
}

// SubjectDimension is the dimension whose tags say what a rule is about.
const SubjectDimension = "subject"
