package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// notShown stands where an address is left out.
const notShown = "(not shown)"

// ShownArgs is a run's arguments as its record holds them, and whether an
// address is left out: as typed, but for the value of a --from that
// project.SecretFault refuses. args is not changed.
func ShownArgs(args []string) (shown []string, left bool) {
	const flag = "--from"
	shown = slices.Clone(args)
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, flag+"="); ok && project.SecretFault(v) != "" {
			shown[i], left = flag+"="+notShown, true
		}
		if i > 0 && args[i-1] == flag && project.SecretFault(a) != "" {
			shown[i], left = notShown, true
		}
	}
	return shown, left
}
