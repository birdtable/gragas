package model

// PinLevel is one line of the pin's level member: how loud the project has
// the rules For names. It moves no rule in or out of the project.
type PinLevel struct {
	// For is all, subject:<name> or rule:<id>.
	For string `json:"for"`
	// Is is how loud they are.
	Is Loudness `json:"is"`
	// In are the folders it covers, relative to the project root,
	// slash-separated; nil for the whole project.
	In []string `json:"in,omitzero"`
	// Reason is why, "" for no reason.
	Reason string `json:"reason,omitzero"`
	// Until is the last day the line holds, YYYY-MM-DD; "" for as long as it
	// stands.
	Until string `json:"until,omitzero"`
	// Line is the line of the pin the element starts on.
	Line int `json:"-"`
}

// Loudness is how loud a rule is.
type Loudness string

// The words of a line of level, the quietest first.
const (
	LoudReport Loudness = "report"
	LoudWarn   Loudness = "warn"
	LoudError  Loudness = "error"
)

// What a line of level is for.
const (
	LevelForAll     = "all"
	LevelForSubject = "subject:"
	LevelForRule    = "rule:"
)
