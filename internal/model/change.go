package model

// The answers to the question about a value of a line of change; "" is none,
// and leaves it open.
const (
	ValueKeep   = "keep"
	ValueFollow = "follow"
)

// PinChange is one line of the pin's change member: one rule with another
// value than the release gives it, for good.
type PinChange struct {
	// Rule is the rule's id or alias.
	Rule string `json:"rule"`
	// Value is the value the setting gets, as JSON reads it, a whole number as
	// an int64; never nil.
	Value any `json:"value"`
	// Was is the release's value that the line replaced, which gragas writes;
	// nil until it has.
	Was any `json:"was,omitzero"`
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
