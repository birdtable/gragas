package model

// CountBaseline is the request of gragas baseline: one baseline of the
// project's baselines file recorded, or its count lowered (spec 16.7). The
// count is the person's: gragas runs no tool to count, and a count may only
// fall.
type CountBaseline struct {
	// ID is the baseline's id, a slug: the baseline it lowers when the file
	// holds it, and the id of a new one when it does not.
	ID string
	// Rule is the rule id or alias whose debt is counted, as typed: an id or
	// alias of the release the project's lock names. A new baseline gives
	// it; "" keeps a recorded one's.
	Rule string
	// Tool is the slug of the tool whose findings are counted. A new
	// baseline gives it; "" keeps a recorded one's.
	Tool string
	// Count is the count, set when Counted is.
	Count int
	// Counted says a count is given.
	Counted bool
	// Owner is the person or team who answers for the debt. A new baseline
	// gives it; "" keeps a recorded one's.
	Owner string
	// Ticket is the issue the debt is followed on, owner/repo#N. A new
	// baseline gives it; "" keeps a recorded one's.
	Ticket string
	// ZeroBy is the day the count must reach zero, YYYY-MM-DD. A new
	// baseline gives it; "" keeps a recorded one's, and a recorded one's may
	// only come earlier.
	ZeroBy string
}
