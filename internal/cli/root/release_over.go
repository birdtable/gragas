package root

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// releaseChain is what an overlay's release says of its chain: the layers, the
// parent first, how many entries each set, changed or left out, and the health
// numbers of the rules they make together. None for a rulebook that is no
// overlay.
func releaseChain(b model.Bundle) []string {
	if len(b.Resolved.Layers) == 0 {
		return nil
	}
	out := []string{strings.Join(b.Resolved.Layers, ", then ")}
	for _, layer := range b.Resolved.Layers {
		said := []string{}
		for _, how := range model.Resolutions() {
			n := 0
			for _, e := range b.Resolved.Entries {
				if e.Layer == layer && e.How == how {
					n++
				}
			}
			if n > 0 {
				said = append(said, fmt.Sprintf("%d %s", n, how))
			}
		}
		if len(said) == 0 {
			said = []string{"none"}
		}
		out = append(out, "entries by "+layer+": "+strings.Join(said, ", "))
	}
	return append(out, healthSaid(b.HealthResolved)...)
}

// healthSaid is a line for each health number: its value, or why it has none,
// so an absent number is never read as a 0 or as left out.
func healthSaid(numbers []model.BundleNumber) []string {
	out := make([]string, 0, len(numbers))
	for _, h := range numbers {
		said := h.Reason
		if h.Value != nil {
			said = fmt.Sprint(*h.Value)
		}
		out = append(out, h.Name+": "+said)
	}
	return out
}
