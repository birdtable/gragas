package model

// MapMark is what the rule arrived at is against the rule left, on one row of
// a rule map (S28).
type MapMark string

// The marks of a rule map row.
const (
	// MapSame is a rule arrived at that asks what the rule left asks.
	MapSame MapMark = "same"
	// MapTighter is a rule arrived at that asks more.
	MapTighter MapMark = "tighter"
	// MapWeaker is a rule arrived at that asks less.
	MapWeaker MapMark = "weaker"
	// MapNone is a rule left that nothing arrives at.
	MapNone MapMark = "none"
)

// MapMarks are the marks in the order a person reads them.
func MapMarks() []MapMark { return []MapMark{MapSame, MapTighter, MapWeaker, MapNone} }

// RuleMapRow is one row a rulebook declares in rulemap/<name>.json: a rule of
// its own, the rule of the mapped rulebook that replaces it, the mark and why.
type RuleMapRow struct {
	// Left is the id of the rule in this rulebook. Decides.
	Left RuleID `json:"left"`
	// Arrived is the id of the rule in the mapped rulebook; "" when the mark
	// is none. Decides.
	Arrived RuleID `json:"arrived,omitempty"`
	// Mark is the mark the author declares. Decides where the two rules'
	// bindings cannot be compared.
	Mark MapMark `json:"mark"`
	// Reason says why, in the author's words. Display only.
	Reason string `json:"reason"`
}

// RuleMapDecl is one file of rulemap/: the rows a rulebook declares toward
// one other rulebook, read in the direction from this one to that one (S28).
type RuleMapDecl struct {
	// Format is the format version the file is written in.
	Format int `json:"format"`
	// Toward is the name of the mapped rulebook, which the file is named for.
	// Decides.
	Toward string `json:"toward"`
	// Version is the release of it the map was made against, as
	// semantic-version text. Decides.
	Version string `json:"version"`
	// Source is where its releases come from. Decides.
	Source string `json:"source"`
	// Fingerprint is the content hash of that release, "" until a person
	// writes it. Decides: what is fetched and does not hash to it is refused.
	Fingerprint Digest `json:"fingerprint"`
	// Rows are the declared rows, in the order written. Decides.
	Rows []RuleMapRow `json:"rows"`
}
