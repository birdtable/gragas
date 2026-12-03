package model

// ProveRequest is the request of prove: which rules it is held to, the run
// level, whether fresh cells run again, and whether it only shows the last
// grid.
type ProveRequest struct {
	// Only are the words of the filter: each a rule's id or a part's slug, or
	// an alias of either. Empty is every rule.
	Only []string
	// Level is the run level, isolated or sandboxed.
	Level Level
	// Force runs every case again, fresh or not.
	Force bool
	// Show prints the last grid and runs nothing.
	Show bool
}
