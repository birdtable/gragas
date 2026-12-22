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
	// File is a path from the repository's root, for a project in a folder
	// below it too: a package.json, a Taskfile, a lefthook file or a hook
	// script.
	File string `json:"file"`
	// Name is the script, task or hook in File, empty for a hook script.
	Name string `json:"name,omitzero"`
}

// HeldState is how one entry of the checks file stands.
type HeldState string

const (
	// HeldIsWired is an entry whose command is where it says.
	HeldIsWired HeldState = "wired"
	// HeldIsMissing is one that holds nothing: Why says what is not there.
	HeldIsMissing HeldState = "missing"
	// HeldIsOutside is one of a rule the project does not have in play.
	HeldIsOutside HeldState = "outside"
	// HeldIsNoEffect is one of a rule a tool holds already.
	HeldIsNoEffect HeldState = "no-effect"
)

// HeldRow is one entry of the checks file, as the check found it.
type HeldRow struct {
	Rule    string    `json:"rule"`
	Command string    `json:"command"`
	File    string    `json:"file"`
	Name    string    `json:"name,omitempty"`
	State   HeldState `json:"state"`
	Why     string    `json:"why,omitempty"`
}

// HeldByOwnCheck is the rules the project's own checks hold and no tool does:
// those with every entry wired, each once, in the file's order.
func (p ProjectCheck) HeldByOwnCheck() []string {
	not := map[string]bool{}
	for _, r := range p.ProjectChecks {
		not[r.Rule] = not[r.Rule] || r.State != HeldIsWired
	}
	var out []string
	for _, r := range p.ProjectChecks {
		if not[r.Rule] {
			continue
		}
		not[r.Rule] = true
		out = append(out, r.Rule)
	}
	return out
}
