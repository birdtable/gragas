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
	// LevelNamed is that --level was given on the command line, which a
	// tool of a ProveLink needs at the isolated level.
	LevelNamed bool
	// Force runs every case again, fresh or not.
	Force bool
	// Show prints the last grid and runs nothing.
	Show bool
}

// ProveLink is a tool whose cases are run at the isolated level only when the
// person named it: they link a folder of the project, Folder, empty for none,
// or Unlisted is set.
type ProveLink struct {
	Tool, Folder string
	// Unlisted is that the plugin does not name the config files its tool runs
	// as code, so no example could be weighed by its name.
	Unlisted bool
	// Unnamed is that the cases are not run: the level is isolated and the
	// person did not name it.
	Unnamed bool
	// Stands is that the grid keeps a result of an earlier run for a case that
	// is not run.
	Stands bool
}
