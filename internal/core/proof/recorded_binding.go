package proof

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// program is the tool that a binding names for an answer of gragas's own.
const program = "gragas"

// recordedPrefix begins each entry of gragas that a recorded run shows.
const recordedPrefix = "record-"

// IsRecorded is whether a recorded run of the project's own command shows the binding. Such an entry is none that gragas
// computes: the project's row is what asks for the run, so it holds no rule without one.
func IsRecorded(b model.Binding) bool {
	return b.Tool == program && b.Rung == 0 && strings.HasPrefix(b.Key, recordedPrefix)
}

// computed is whether gragas answers the binding itself and no recorded run shows it. No pair of such a binding is run.
func computed(b model.Binding) bool {
	return b.Tool == program && b.Rung < model.MaxRung && !IsRecorded(b)
}

// behindComputed is behind for a binding that gragas computes. It holds none of the cells, since no run made one.
func behindComputed(tested *model.Tested, celled bool) (Behind, bool) {
	named := tested.NamesTools() && slices.ContainsFunc(tested.Tools, func(v model.Version) bool { return v.Name == program })
	got := Behind{OutsideTested: tested.NamesTools() && !named}
	got.Computed = named || celled && !got.OutsideTested
	return got, got.OutsideTested || got.Computed
}
