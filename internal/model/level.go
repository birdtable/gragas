package model

// PinLevel is one line of the pin's level member: how loud the project has
// the rules For names. It moves no rule in or out of the project.
type PinLevel struct {
	// For is all, new, book:<name>, subject:<name> or rule:<id>.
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
	// Owner answers for the line, ApprovedBy agreed to it, and ReviewBy is the
	// day, YYYY-MM-DD, to look at it again: each "" where the line holds none.
	// An approval is a recorded name, which nothing verifies.
	Owner      string `json:"owner,omitzero"`
	ApprovedBy string `json:"approved_by,omitzero"`
	ReviewBy   string `json:"review_by,omitzero"`
	// Line is the line of the pin the element starts on.
	Line int `json:"-"`
	// Package is the folder, from the project's, of the package whose pin
	// holds the line, and File that pin's path; both "" for a line of the
	// project's own pin.
	Package string `json:"-"`
	File    string `json:"-"`
	// Waiting says the line is no pin's: it is the lock's, which has a rule
	// that waits built at report.
	Waiting bool `json:"-"`
	// OfBook says the line is no pin's: it is the level the rulebook's own
	// line on its base has the rule at.
	OfBook bool `json:"-"`
}

// Loudness is how loud a rule is.
type Loudness string

// The words of a line of level, the quietest first.
const (
	LoudReport Loudness = "report"
	LoudWarn   Loudness = "warn"
	LoudError  Loudness = "error"
)

// Rank orders the words. No word is the release's own severity, which no line
// has lowered, so it is the loudest.
func (l Loudness) Rank() int {
	switch l {
	case LoudReport:
		return 0
	case LoudWarn:
		return 1
	case LoudError:
		return 2
	}
	return 3
}

// What a line of level is for.
const (
	LevelForAll     = "all"
	LevelForSubject = "subject:"
	// LevelForBook is every rule of one of the project's rulebooks.
	LevelForBook = "book:"
	LevelForRule = "rule:"
	// LevelForNew is the rules that wait and were not in force.
	LevelForNew = "new"
)
