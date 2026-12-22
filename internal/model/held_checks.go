package model

// HeldChecks are the rules a project says a check of its own holds:
// .gragas/checks.json. gragas reads where each is wired and runs none.
type HeldChecks struct {
	Checks []HeldCheck `json:"checks"`
	Format int         `json:"format"`
}

// HeldCheck is one such check of one rule. A rule may have several.
type HeldCheck struct {
	// Command is what the project runs, word for word as it is wired.
	Command string    `json:"command"`
	Rule    string    `json:"rule"`
	Wired   HeldWired `json:"wired"`
}

// HeldWired is the place that runs a command.
type HeldWired struct {
	// File is a path in the project: a package.json, a Taskfile, a lefthook
	// file or a hook script.
	File string `json:"file"`
	// Name is the script, task or hook in File, empty for a hook script.
	Name string `json:"name,omitzero"`
}
