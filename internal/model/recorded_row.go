package model

// RecordedState is what the recorded runs of a project say of one rule.
type RecordedState string

// The four states of a rule that a recorded run shows.
const (
	RecordedIsShown      RecordedState = "shown"
	RecordedIsNotChecked RecordedState = "not-checked"
	RecordedIsFault      RecordedState = "fault"
	RecordedIsRefused    RecordedState = "refused"
)

// RecordedRow is one rule held to one recorded run, or to none.
type RecordedRow struct {
	Rule string `json:"rule"`
	// Run is the run's name with no quotes around it, empty where the project has none for the rule.
	Run string `json:"run,omitempty"`
	// Asked is whether the project's checks file asks for the run.
	Asked bool          `json:"asked"`
	State RecordedState `json:"state"`
	// Why is what the run lacks or shows, empty for one that shows its rule.
	Why []string `json:"why,omitempty"`
	// Own is what was taken on the run's own word.
	Own []string `json:"own,omitempty"`
}

// RecordedUnchecked is the rules no recorded run could show, each once, in the order of rows. A rule one run shows and
// another cannot is one of them.
func RecordedUnchecked(rows []RecordedRow) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		if r.State == RecordedIsNotChecked && !seen[r.Rule] {
			seen[r.Rule] = true
			out = append(out, r.Rule)
		}
	}
	return out
}
