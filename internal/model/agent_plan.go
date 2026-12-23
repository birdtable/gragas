package model

// AgentPlan is what brings the files of one harness up to date.
type AgentPlan struct {
	// Targets are the files written and removed.
	Targets []Target
	// Written is the list once the targets are applied, in path order.
	Written []WrittenFile
	// Asked are the paths of files gragas does not hold that a target would
	// replace, which the plan names and which wait for the yes.
	Asked []string
	// Edited are gragas's own files that were edited since it wrote them, and
	// Left the listed ones gragas writes no file by the name of. No target
	// touches either: the plan names each.
	Edited, Left []string
	// Cased are listed files a fresh one's name differs from in case only,
	// also where both names hold the same bytes. They leave the list.
	Cased []string
}
