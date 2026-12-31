package model

// RuleState is what `gragas check --list` says of how a rule is checked.
type RuleState string

// The states. Each listed rule has exactly one.
const (
	// StateChecked is a rule a linter's entry holds, whole or in part.
	StateChecked RuleState = "checked"
	// StateRecorded is a rule that only a recorded run holds.
	StateRecorded RuleState = "recorded"
	// StateTextOnly is a rule a reader judges, or one with no check.
	StateTextOnly RuleState = "text only"
	// StateWaiting is a rule nothing holds since the pin names no place it
	// needs.
	StateWaiting RuleState = "waiting"
	// StateNotChecked is a rule with a check that does not hold here.
	StateNotChecked RuleState = "not checked"
	// StateLeftOut is a rule the project leaves out with no last day.
	StateLeftOut RuleState = "left out"
	// StateNotTaken is a rule of a part the project does not take.
	StateNotTaken RuleState = "not taken"
	// StateGone is a rule of the ref's release that today's has not.
	StateGone RuleState = "gone"
	// StateUnknown is a rule whose state no run could know, since a tool
	// could not be asked; only in a list since a ref.
	StateUnknown RuleState = "unknown"
)

// ListedRule is one rule of the list, each rule once.
type ListedRule struct {
	Rule RuleID
	// Own says the rule is one of the project's own.
	Own bool
	// From is the rulebook the rule is taken from.
	From     string
	Strength Strength
	Status   Status
	State    RuleState
	// Partial says the checks that hold it miss a part of it.
	Partial bool
	// Why is gragas's own sentence, for a rule that is text only or not checked,
	// and for a waiting rule the ids of its places.
	Why string
	// NoTool is why no tool can judge the rule, "" where it does not say.
	NoTool string
	// Differences are the project's own lines about the rule.
	Differences []RuleDifference
	// Now and Was are set with --since: Was is nil for a rule the ref's
	// release has not, Now for one that is gone.
	Now, Was *RuleStanding
}

// How a project differs on a rule.
const (
	// DiffLeftOut is a rule left out with no last day.
	DiffLeftOut = "left_out"
	// DiffWaived is a rule left out until a day.
	DiffWaived = "waived"
	// DiffOwnLine is a line of the project's own linter file that gives the
	// rule something else than the release does.
	DiffOwnLine = "own_line"
	// DiffChanged is a line of the pin's change: the rule holds with another
	// value. check --list --json leaves it out, as the contract has no kind
	// for it.
	DiffChanged = "changed"
	// DiffClaimed is a line of the pin's change that claims the rule for a
	// rule of another tool, which gragas does not run. It holds nothing.
	DiffClaimed = "claimed"
	// DiffProven is a DiffClaimed line whose command proved the rule by its
	// examples, as recorded on this machine. It holds nothing either.
	DiffProven = "proven"
)

// RuleDifference is one line by which the project differs on a rule. What
// nobody wrote down is "".
type RuleDifference struct {
	// Path is where, "." for the whole project.
	Kind, Path, Reason, Owner, ApprovedBy, Until string
	// Value says of a line of change which setting gets which value, or for
	// a claim which tool's rule it names.
	Value string
	// Package is the folder of the package whose pin holds the line, "" for
	// the project's, and Lifted the folders where a package lifts it; the
	// screen names them and the document does not.
	Package, Lifted string
	// Word and Line say of an own line how it stands to the release and where;
	// the screen names them and the document does not.
	Word OwnWord
	Line int
}

// Masked is d with each word of a line of change as say has it. A word is asked
// about whole, before ChangeSaid cuts it: a names list knows no half a name.
func (d RuleDifference) Masked(say func(string) string) RuleDifference {
	d.Value, d.Path, d.Reason, d.Owner, d.ApprovedBy = say(d.Value), say(d.Path), say(d.Reason), say(d.Owner), say(d.ApprovedBy)
	return d
}

// OfChange says d is a line of the pin's change.
func (d RuleDifference) OfChange() bool {
	return d.Kind == DiffChanged || d.Kind == DiffClaimed || d.Kind == DiffProven
}

// ChangeSaid is a line of the pin's change in words: what, where, why and by
// whom. The words are the project's, so each is escaped and a long one is cut.
func (d RuleDifference) ChangeSaid() string {
	word := "changed "
	switch d.Kind {
	case DiffClaimed:
		word = "claimed by "
	case DiffProven:
		word = "proven on this machine by "
	}
	out := word + cutShown(d.Value) + " in " + cutShown(d.Path) + " because " + cutShown(d.Reason)
	if d.Owner != "" {
		out += " by " + cutShown(d.Owner)
	}
	if d.ApprovedBy != "" {
		out += " approved by " + cutShown(d.ApprovedBy)
	}
	return out
}

// mostSaid is the most bytes of one word of a line of change that is shown.
const mostSaid = 200

// CutShown is cutShown, for the words of another rulebook.
func CutShown(text string) string { return cutShown(text) }

// cutShown is text as Shown, cut after mostSaid bytes of it at a whole
// character, with "..." where it is cut.
func cutShown(text string) string {
	if len(text) > mostSaid {
		at := mostSaid
		// a byte 10xxxxxx is inside a character, not its first
		for at > 0 && text[at]&0xC0 == 0x80 {
			at--
		}
		text = text[:at] + "..."
	}
	return Shown(text)
}

// Whether a project takes a rule, by its pin and release alone.
const (
	TakenYes     = "yes"
	TakenLeftOut = "left out"
	TakenNot     = "not taken"
)

// RuleStanding is what a release and a pin's lines say of a rule, with no run
// of any tool.
type RuleStanding struct {
	// From is the ref's rulebook for the rule; it is not compared.
	From        string
	Taken       string
	Strength    Strength
	Status      Status
	Differences []RuleDifference
}

// ListedSince is the ref a list is narrowed to, as the run was given it and
// masked, and the full name of the commit it stood for.
type ListedSince struct {
	Ref, Commit string
	// Unasked says a tool could not be asked, so the project's own lines are
	// not in the list.
	Unasked bool
}

// SameDifferences says whether a and b hold the same lines for the same
// folders, in whatever order.
func SameDifferences(a, b []RuleDifference) bool {
	left := map[RuleDifference]int{}
	for _, d := range a {
		left[d]++
	}
	for _, d := range b {
		if left[d] == 0 {
			return false
		}
		left[d]--
	}
	return len(a) == len(b)
}
