package release

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// FixedTested is the tested set a release fixes at its yes: the identity's
// set claimed, with the tools, the adapters and the oldest engine prove's
// proposal names in their place. The proposal names no plugin and no kit, so
// those stay as the identity holds them. With no proposal the claim stands as
// it is. Neither argument is changed.
func FixedTested(claimed, proposed *model.Tested) *model.Tested {
	if proposed == nil {
		return claimed
	}
	out := model.Tested{
		Tools:     slices.Clone(proposed.Tools),
		Adapters:  slices.Clone(proposed.Adapters),
		MinEngine: proposed.MinEngine,
	}
	if claimed != nil {
		out.Plugins = slices.Clone(claimed.Plugins)
		out.Kits = slices.Clone(claimed.Kits)
	}
	return &out
}
