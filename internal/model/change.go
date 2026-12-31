package model

// PinChange is one line of the pin's change member: one rule with another
// value than the release gives it, for good, or claimed for another tool.
type PinChange struct {
	// Rule is the rule's id or alias.
	Rule string `json:"rule"`
	// Value is the value the setting gets, as JSON reads it, a whole number as
	// an int64; nil for a claim, and
	// for no other line.
	Value any `json:"value,omitzero"`
	// By makes the line a claim that another tool holds the rule, nil for a
	// line with a value.
	By *ClaimBy `json:"by,omitzero"`
	// Files are the files the claim's tool reads, relative to the project root.
	Files []string `json:"files,omitzero"`
	// Try is the command an example is tried with: the program and each
	// argument, {file} once.
	Try []string `json:"try,omitzero"`
	// Tool and Key name the setting of a rule that has several, both or
	// neither.
	Tool string `json:"tool,omitzero"`
	Key  string `json:"key,omitzero"`
	// In are the folders it holds in, relative to the project root,
	// slash-separated; nil for the whole project.
	In []string `json:"in,omitzero"`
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
