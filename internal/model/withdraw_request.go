package model

// WithdrawRelease is the request of gragas withdraw: one release of this
// rulebook, added to its withdrawn list with the reason (S11). Nothing takes
// a withdrawal back (A9), so the command asks for the release by name
// besides the yes.
type WithdrawRelease struct {
	// Release is the version withdrawn, major.minor.patch: a release this
	// rulebook tagged v<release>.
	Release string
	// Reason is the sentence the list keeps, on one line.
	Reason string
}
