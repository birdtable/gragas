package coreapi

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// unreadPlugins refuses the first tool of bare, the plugins that write no
// preset, whose config no row of readers reads: a release holds only the
// plugins that write a preset, so check would find none for that tool. A row
// that reads no config, of the kind count-only or no-config, is no reader.
func unreadPlugins(readers Readers, bare map[string]model.PluginRef) error {
	for _, tool := range slices.Sorted(maps.Keys(bare)) {
		if slices.ContainsFunc(readers.Rows, func(r Reader) bool {
			return r.Tool == tool && len(r.Files) > 0 && r.Kind != kindCountOnly
		}) {
			continue
		}
		if readers.Refused != "" {
			return &release.Refusal{Msg: readers.Refused, Hint: "a release with a plugin that writes no preset needs the readers file read", Advice: true}
		}
		return &release.Refusal{
			Msg:  fmt.Sprintf("the plugin %s %s of %s writes no preset, and gragas has no reader of %s's config, so the release would not hold it", bare[tool].Name, bare[tool].Version, tool, tool),
			Hint: fmt.Sprintf("lock a plugin of %s that writes a preset, or take %s out of the lock", tool, bare[tool].Name), Advice: true,
		}
	}
	return nil
}
