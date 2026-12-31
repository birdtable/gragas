package model

// HeldChecks are the rules a project says a check of its own holds:
// .gragas/checks.json. gragas reads where each is wired and runs none.
type HeldChecks struct {
	Checks []HeldCheck `json:"checks"`
	Format int         `json:"format"`
	// CheckFolders are the folders whose files are each asked for a caller,
	// and Uncalled those of them that none in the repository calls.
	CheckFolders []string         `json:"check_folders,omitzero"`
	Uncalled     []UncalledScript `json:"uncalled,omitzero"`
}

// UncalledScript is a file that only people or another system call: why, and
// the last day the row holds.
type UncalledScript struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Until  string `json:"until"`
}

// HeldCheck is one such check of one rule. A rule may have several.
type HeldCheck struct {
	// Command is what the project runs, word for word as it is wired.
	Command string `json:"command"`
	// Recorded asks for a recorded run of Command; nil asks for none.
	Recorded *HeldRecorded `json:"recorded,omitzero"`
	Rule     string        `json:"rule"`
	Wired    HeldWired     `json:"wired"`
}

// HeldWired is the place that runs a command.
type HeldWired struct {
	// File is a path from the repository's root, for a project in a folder
	// below it too: a package.json, a Taskfile, a lefthook file, a hook
	// script or a workflow of .github/workflows.
	File string `json:"file"`
	// Name is the script, task, hook or job in File, empty for a hook script.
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
	// HeldIsNotKnown is one whose command is where it says, of a rule that a tool
	// may hold already: Why says what was not asked.
	HeldIsNotKnown HeldState = "not-known"
)

// HeldRow is one entry of the checks file, as the check found it.
type HeldRow struct {
	Rule    string    `json:"rule"`
	Command string    `json:"command"`
	File    string    `json:"file"`
	Name    string    `json:"name,omitempty"`
	State   HeldState `json:"state"`
	Why     string    `json:"why,omitempty"`
	// WordAlone is a wired entry of a rule that a recorded run shows, where the
	// entry asks for no run: the project's word alone holds the rule.
	WordAlone bool `json:"word_alone,omitzero"`
}

// HeldByOwnCheck is HeldByOwnCheck of the check's rows.
func (p ProjectCheck) HeldByOwnCheck() []string { return HeldByOwnCheck(p.ProjectChecks) }

// HeldByOwnCheck is the rules the project's own checks hold and no tool does:
// those with every entry wired, each once, in the file's order.
func HeldByOwnCheck(rows []HeldRow) []string {
	not := map[string]bool{}
	for _, r := range rows {
		not[r.Rule] = not[r.Rule] || r.State != HeldIsWired
	}
	var out []string
	for _, r := range rows {
		if not[r.Rule] {
			continue
		}
		not[r.Rule] = true
		out = append(out, r.Rule)
	}
	return out
}

// ChecksOf are the rows of one rule.
func ChecksOf(rows []HeldRow, rule string) []HeldRow {
	var out []HeldRow
	for _, r := range rows {
		if r.Rule == rule {
			out = append(out, r)
		}
	}
	return out
}
