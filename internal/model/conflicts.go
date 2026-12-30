package model

import "slices"

// Entry conflicts: two bindings of one resolved rulebook that name the same
// tool entry with different values, options or severity, or a child that gives an owner its
// parent does not (docs/spec.md, S8).
// Types only (A4); link.Conflicts builds them and the listing draws them.
// Every field says what it decides or that it is display only (arch.ports.19).

// EntryRef is a tool entry: the tool, the target type and the key.
type EntryRef struct {
	// Tool is the tool's slug. Decides: which adapter compares the values.
	Tool string `json:"tool"`
	// Target is what the entry is about. Decides.
	Target TargetType `json:"target"`
	// Key is the tool's entry. Decides.
	Key string `json:"key"`
}

// What two bindings of an entry can differ in.
const (
	DiffValue    = "value"
	DiffOptions  = "options"
	DiffSeverity = "severity"
	// DiffOwner is a child's binding that gives an owner the rule it tightens
	// does not.
	DiffOwner = "owner"
)

// ConflictSide is one binding of a conflicting entry, with the rule that holds
// it.
type ConflictSide struct {
	// Ref names the binding by what decides it. Decides: the binding that is
	// blocked.
	Ref BindingRef `json:"-"`
	// Ships is whether the presets hold the binding all the same: it states the
	// entry as the winner does, or, while the conflict is open, as every active
	// rule of it does against a trial rule. Decides: what the presets hold.
	Ships bool `json:"-"`
	// Rule is the rule that holds the binding. Display only.
	Rule RuleID `json:"rule"`
	// Target is the target the binding names where it is not the entry's, ""
	// where it is. Display only.
	Target TargetType `json:"target,omitempty"`
	// Value is the entry's value in the binding. Display only.
	Value any `json:"value,omitempty"`
	// Options are the entry's options in the binding. Display only.
	Options map[string]any `json:"options,omitempty"`
	// Severity is the binding's severity. Display only.
	Severity Severity `json:"severity"`
}

// Conflict is one entry two or more bindings of the resolved rulebook set
// differently.
type Conflict struct {
	// Entry is the tool entry the bindings share, at the target of the first of
	// them: a side at another target names its own. Decides.
	Entry EntryRef `json:"entry"`
	// Differs says what the bindings differ in, of value, options, severity
	// and owner, in that order. Decides: nothing past the listing.
	Differs []string `json:"differs"`
	// Sides are the conflicting bindings, in the order of the rules. Decides:
	// which bindings the conflict blocks.
	Sides []ConflictSide `json:"sides"`
	// Winner is the rule a decision names as the winner of the conflict, ""
	// while the conflict is open. Decides: a conflict with a winner is
	// resolved and blocks nothing.
	Winner RuleID `json:"winner,omitempty"`
	// TrialNamed is the trial rule a decision names over an active rule of the
	// conflict, which settles nothing; "" where none does. Display only.
	TrialNamed RuleID `json:"-"`
}

// Open says whether the conflict blocks its bindings.
func (c Conflict) Open() bool { return c.Winner == "" }

// Chain is the resolved chain as the standing of a rule reads it (S32's third
// input): the conflicts of the resolved rulebook, of which the open ones block
// the bindings they name.
type Chain struct {
	// Conflicts are the entry conflicts, by entry. Decides: the blocked
	// bindings.
	Conflicts []Conflict `json:"conflicts"`
	// Tightened are the bindings a tighter one of an importer or a child
	// replaces. Decides: no preset holds one.
	Tightened []BindingRef `json:"-"`
	// Apart are the entries stated two ways by rules that each apply where the
	// other doesn't: no conflict, and each project takes its own.
	Apart []Apart `json:"-"`
}

// Apart is one entry and its statements, each the bindings that state it alike.
type Apart struct {
	Entry      EntryRef
	Statements [][]BindingRef
	// Stands is the one of Statements, from 1, that alone is held by an active
	// rule, and 0 where none or several are. Decides: what the release holds.
	Stands int
}

// Withholds says whether no preset holds the binding: a tighter one replaces
// it, or it is in a conflict, open or resolved, and another statement of the
// entry ships or none does.
func (c Chain) Withholds(ref BindingRef) bool {
	if slices.Contains(c.Tightened, ref) {
		return true
	}
	for _, k := range c.Conflicts {
		for _, s := range k.Sides {
			if s.Ref == ref && !s.Ships {
				return true
			}
		}
	}
	return false
}

// Blocks says whether a binding is in an open conflict.
func (c Chain) Blocks(ref BindingRef) bool {
	for _, k := range c.Conflicts {
		if !k.Open() {
			continue
		}
		for _, s := range k.Sides {
			if s.Ref == ref {
				return true
			}
		}
	}
	return false
}

// ConflictsCheck is the id every result of conflicts carries in SARIF, listed
// in the tool's checks.
const ConflictsCheck = EnginePart + ".conflicts.1"

// ConflictsListing is what the conflicts command lists: the entry conflicts of
// the rulebook, open and resolved.
type ConflictsListing struct {
	// Dir is the folder of the rulebook below the root, "" for the root.
	// Display only.
	Dir string `json:"dir"`
	// Conflicts are the conflicts, by entry in the order the rules hold them.
	// Decides: the closing word.
	Conflicts []Conflict `json:"conflicts"`
}

// Open is how many conflicts block their bindings.
func (l ConflictsListing) Open() int {
	n := 0
	for _, c := range l.Conflicts {
		if c.Open() {
			n++
		}
	}
	return n
}

// Word is how conflicts ends: findings when any is open, otherwise done.
func (l ConflictsListing) Word() Word {
	if l.Open() > 0 {
		return Findings
	}
	return Done
}
