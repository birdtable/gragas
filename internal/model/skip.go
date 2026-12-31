package model

// Skip is one line of the pin's skip member: a rule the project leaves out, or
// a tag it no longer declares. It holds a Rule or a Tag, never both. One with
// an Until is a waiver, and holds a Reason and an Owner.
type Skip struct {
	// Rule is the rule's id or alias; "" for a line of a tag, which is a line
	// of no rule.
	Rule string `json:"rule,omitzero"`
	// Tag is a tag, as dimension:name, that the pin or a package's manifest
	// declared and declares no more; "" for a line of a rule. Such a line holds
	// a Reason.
	Tag string `json:"tag,omitzero"`
	// Subject is a tag of the subject dimension, by its name, for a line of
	// every rule of that subject; "" for any other line.
	Subject string `json:"subject,omitzero"`
	// In are the folders it covers, relative to the project root,
	// slash-separated; nil for the whole project.
	In []string `json:"in,omitzero"`
	// Reason is why the rule is left out, or the tag was taken out.
	Reason string `json:"reason,omitzero"`
	// Until is the last day the rule is left out, YYYY-MM-DD; "" for as long
	// as the line stands.
	Until string `json:"until,omitzero"`
	// Owner is a person or team.
	Owner string `json:"owner,omitzero"`
	// ApprovedBy is who agreed to it.
	ApprovedBy string `json:"approved_by,omitzero"`
	// ReviewBy is the day to look at it again, YYYY-MM-DD.
	ReviewBy string `json:"review_by,omitzero"`
	// Line is the line of the pin the element starts on.
	Line int `json:"-"`
	// Lift is a line of a package's pin that lifts a skip of the project's pin
	// in the package.
	Lift bool `json:"-"`
	// Except are the folders in which a package's lift takes this line back.
	Except []string `json:"-"`
	// Package is the folder of the package whose pin holds the line, and File
	// that pin, both "" for a line of the project's pin.
	Package string `json:"-"`
	File    string `json:"-"`
}

// The fields of a skip a person is asked for.
const (
	SkipUntil  = "until"
	SkipReason = "reason"
	SkipOwner  = "owner"
)
