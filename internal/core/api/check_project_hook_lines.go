package coreapi

// The hook lines of the placed checks, and which paths they hold.

import (
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// hookLines takes the hook line init prints for each placed tool.
func (c *placedCheck) hookLines(repo fs.FS, tiers map[string]string) {
	for _, tool := range c.from.tools() {
		if why := c.judged.nothing(c.from.manifests[tool]); why != "" {
			mask := loginsThen(c.names.Mask)
			sayNothing(&c.out, mask(tool), mask(why))
			continue
		}
		if line, why := hookLine(tool, c.from.runs[tool], tiers[tool], wired{repo: repo}); why == "" && noGoModule(tool, c.from.manifests[tool], repo, c.l.Folder) == "" {
			*c.hooks = append(*c.hooks, line)
		}
	}
}

// holds says whether the lock holds a file at at.
func (c *placedCheck) holds(at string) bool {
	return slices.ContainsFunc(c.l.Records.Lock.Tools, func(h model.LockFile) bool { return h.Path == at })
}
