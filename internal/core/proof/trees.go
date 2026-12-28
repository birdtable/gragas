package proof

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TakesTrees is whether the plugin of manifest m runs a pair whose sides are
// trees of several files.
func TakesTrees(m plugin.Tool) bool { return m.PairTrees != nil && *m.PairTrees }

// OneFileAlone is why a pair of several files is not run for tool, whose plugin
// takes none. Prove and bind say it, so a pair bind takes is one prove runs.
func OneFileAlone(tool string) error {
	return fmt.Errorf("the plugin of %s takes no pair of several files, so the pair is not run", tool)
}
