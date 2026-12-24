package model

// PageStanding is what the engine works out of a rulebook for the explorer's
// page, and the rulebook does not state: the rows of the standing tables. A
// load without a part of it raises nothing and reads every enforced rule as
// planned, no conflict as open or no trial as shipped, so a caller fills each
// part, also with none.
type PageStanding struct {
	// Proven and Blocked are what link.StandingFacts answers.
	Proven, Blocked []BindingPlace
	// Cells are the proof grid's cells as proof.Named gives them.
	Cells []Cell
	// Open are the rulebook's open conflicts.
	Open []Conflict
	// Trials are the releases that shipped the rules on trial.
	Trials Trials
}

// Trials are the releases that shipped each rule on trial.
type Trials struct {
	// Releases are each rule's, in release order.
	Releases map[RuleID][]string
	// NotCounted says why they were not counted, "" where they were: no
	// release listed is then none.
	NotCounted string
	// Published is NotCounted in the engine's own words, for a document
	// others read, since git's words can name a folder of this machine; ""
	// where NotCounted is already the engine's.
	Published string
}
