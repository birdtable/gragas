package model

import (
	"strings"
)

// The answers to the question about a value of a line of change; "" is none,
// and leaves it open.
const (
	ValueKeep   = "keep"
	ValueFollow = "follow"
)

// PinChange is one line of the pin's change member: one rule with another
// value, or in other words, than the release gives it, for good, or claimed
// for another tool.
type PinChange struct {
	// Rule is the rule's id or alias.
	Rule string `json:"rule"`
	// Value is the value the setting gets, as JSON reads it, a whole number as
	// an int64; nil for a claim and where the line gives words alone.
	Value any `json:"value,omitzero"`
	// Was is the release's value that the line replaced, which gragas writes;
	// nil until it has, and for a claim.
	Was any `json:"was,omitzero"`
	// By makes the line a claim that another tool holds the rule, nil for a
	// line with a value.
	By *ClaimBy `json:"by,omitzero"`
	// Files are the files the claim's tool reads, relative to the project root.
	Files []string `json:"files,omitzero"`
	// Try is the command an example is tried with: the program and each
	// argument, {file} once.
	Try []string `json:"try,omitzero"`
	// Sentence, ReasonText and Examples are the project's words for the rule
	// in place of the rulebook's; "" and nil where the line gives none.
	Sentence   string       `json:"sentence,omitzero"`
	ReasonText string       `json:"reason_text,omitzero"`
	Examples   *PinExamples `json:"examples,omitzero"`
	// WasWords holds the rulebook's words that the line's replaced, which
	// gragas writes; nil until it has.
	WasWords *PinWords `json:"was_words,omitzero"`
	// Tool and Key name the setting of a rule that has several, both or
	// neither.
	Tool string `json:"tool,omitzero"`
	Key  string `json:"key,omitzero"`
	// In are the folders it holds in, relative to the project root,
	// slash-separated; nil for the whole project.
	In []string `json:"in,omitzero"`
	// Over are the values of the rulebooks that differ which the line was
	// given for, each rulebook once; nil for a line that answers no conflict.
	Over []PinOver `json:"over,omitzero"`
	// Reason is why.
	Reason string `json:"reason"`
	// Owner is a person or team.
	Owner string `json:"owner,omitzero"`
	// ApprovedBy is who agreed to it.
	ApprovedBy string `json:"approved_by,omitzero"`
	// ReviewBy is the day to look at it again, YYYY-MM-DD.
	ReviewBy string `json:"review_by,omitzero"`
	// Line is the line of the pin the element starts on.
	Line int `json:"-"`
}

// ClaimBy is the tool a claim names and that tool's own rule.
type ClaimBy struct {
	Tool string `json:"tool"`
	Rule string `json:"rule"`
}

// PinExamples are the two files of a project's own examples of a rule, each a
// slash-separated path from the project's root.
type PinExamples struct {
	Good string `json:"good"`
	Bad  string `json:"bad"`
}

// ExampleLanguage is the language of an example file, by its name: its last
// extension, where a last .txt only keeps a compiler away from the file, so
// good.go.txt is Go as good.go is.
func ExampleLanguage(file string) string {
	if under := extension(strings.TrimSuffix(file, ".txt")); under != "" {
		return under
	}
	return extension(file)
}

// extension is the name's last dot and what follows it, "" where it has none.
func extension(file string) string {
	name := file[strings.LastIndexByte(file, '/')+1:]
	if at := strings.LastIndexByte(name, '.'); at >= 0 {
		return name[at:]
	}
	return ""
}

// PinWords are the rulebook's words that a line of change replaced: the
// sentence as text, the reasoning and the examples by digest.
type PinWords struct {
	Sentence   string `json:"sentence,omitzero"`
	ReasonText string `json:"reason_text,omitzero"`
	Examples   string `json:"examples,omitzero"`
}

// PinOver is the value one rulebook gave a setting when a line of change was
// written to answer for it.
type PinOver struct {
	// Book is the rulebook, a name the pin lists.
	Book string `json:"book"`
	// Value is what it had, as PinChange.Value is held; never nil.
	Value any `json:"value"`
}
