package model

// StoredRule is one row of the rules table, the row a rule is in the published
// tables: its id, its statement and strength, where it is in its life, and
// where it came from. The words of its reasoning, its tags, scopes, sources
// and bindings are rows of tables of their own and have commands of their own.
type StoredRule struct {
	// RuleID is the rule's own name, <part>.<concern>.<n>.
	RuleID RuleID `json:"rule_id"`
	// Statement is what the rule says.
	Statement string `json:"statement"`
	// Strength is how firmly it binds.
	Strength Strength `json:"strength"`
	// Status is where the rule is in its life.
	Status Status `json:"status"`
	// Origin is how the rule came to be.
	Origin Origin `json:"origin"`
	// ReplacedBy is the rule that replaces this one; nil, and written null,
	// when none does.
	ReplacedBy *RuleID `json:"replaced_by_rule_id"`
	// ReviewBy and ZeroBy are the rule's two dates, YYYY-MM-DD; nil, and left
	// out of the line, when it has none.
	ReviewBy *string `json:"review_by,omitempty"`
	ZeroBy   *string `json:"zero_by,omitempty"`
}

// NewStoredRule is the request of rule new over the store: a draft rule, the
// next of its concern, proposed and authored.
type NewStoredRule struct {
	// Part and Concern are the slugs the rule's id is made of.
	Part, Concern string
	// Layer is the layer of the part, "" where the rulebook's files or tags
	// say it.
	Layer string
	// Statement is the rule in one sentence and Strength how firmly it binds.
	Statement string
	Strength  Strength
	// Sources are the slugs of the sources the statement rests on.
	Sources []string
}

// EditStoredRule is the request of rule edit over the store: the words of a
// rule, how firmly it binds, who answers for it and its two dates. A nil field
// is left alone, and an empty owner or date takes it away. The status has
// commands of its own.
type EditStoredRule struct {
	ID        RuleID
	Statement *string
	Strength  *Strength
	// Owner is the name in the rule's tag of dimension owner.
	Owner            *string
	ReviewBy, ZeroBy *string
	// Sources are the slugs of sources to cite; an edit adds them and takes
	// none away.
	Sources []string
}

// RetireStoredRule is the request of rule retire over the store: the rule
// stays, its id with it, and its status becomes retired. ReplacedBy names the
// rule that takes its place, when one does, and Reason says why, on one line,
// or is "".
type RetireStoredRule struct {
	ID         RuleID
	ReplacedBy RuleID
	Reason     string
}

// PromoteStoredRule is the request of rule promote over the store: the rule
// moves one step up, on Decision, a decision the rulebook holds.
type PromoteStoredRule struct {
	ID       RuleID
	Decision string
}

// DemoteStoredRule is the request of rule demote over the store: an active or
// trial rule goes back to proposed, for Reason, one line.
type DemoteStoredRule struct {
	ID     RuleID
	Reason string
}

// GovernRulebook is the request of decision govern: one field of the
// governance, by the name rulebook.json's reader gives it, its new value in
// words, and Decision, a decision the rulebook holds.
type GovernRulebook struct {
	Decision, Field, Value string
}

// RuleWrite is one file a rule plan makes: the whole of the file, or, when
// Append, the line that is added to it.
type RuleWrite struct {
	// Path is the file, relative to the rulebook's root.
	Path string
	// Data is the file's new bytes, or the one line to add when Append.
	Data []byte
	// Append adds Data as a line; otherwise Data replaces the file.
	Append bool
	// Before is the digest of the file the plan read, "" when it was not
	// there: a plan is applied only to a file that still holds it.
	Before Digest
}

// RuleStorePlan is what a rule command shows and then does: the rule as it is
// to be, the file it changes, and the one history entry that records it.
type RuleStorePlan struct {
	// Argv is the command that was planned, word by word from gragas on,
	// without --apply. A line to type is made from it, for the shell it is
	// typed in.
	Argv []string
	// Command is Argv as the history entry and the run's journal keep it: one
	// line, the same whatever shell the plan was made in.
	Command string
	// Summary says in one line what the plan does.
	Summary string
	// Rule is the rule as it stands after the plan.
	Rule StoredRule
	// Entry is the history entry the plan appends, numbered and chained.
	Entry HistoryEntry
	// Writes are the files the plan changes, history.jsonl last.
	Writes []RuleWrite
	// Shown is what a person is shown of Writes, a line each: the row that
	// changes before and after, and each row that is added. A name of the
	// names list is hidden in it, and no other row is in it.
	Shown []string
	// Notice says why no name was hidden when a names list is set and could
	// not be used, "" otherwise.
	Notice string
	// Notes is what a tool's plugin said while the plan was made, a line
	// each, with a name of the names list hidden.
	Notes []string
	// Digest is the digest of the plan: the command and the bytes it writes.
	Digest Digest
}

// RuleRefused is a rule request the plan will not make, with the line that
// tells a person what to type instead.
type RuleRefused struct {
	// Msg says what is wrong and Hint what to do about it.
	Msg, Hint string
	// NotReady is that this machine lacks what the answer needs: nothing is
	// wrong with what was asked.
	NotReady bool
	// Argv is a command for the person to type, words to fill in and all, its
	// last two what the run's command lacked. The root writes its line in the
	// run's shell, after Hint.
	Argv []string
}

func (r *RuleRefused) Error() string { return r.Msg }

// TableRewrite is the write validate plans: each table file with a line that is
// not in its canonical form, whole, in that form.
type TableRewrite struct {
	// Writes are the files, each replaced as a whole.
	Writes []RuleWrite
	// Lines counts the lines that are written in another form.
	Lines int
}
