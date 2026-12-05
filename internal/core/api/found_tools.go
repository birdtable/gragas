package coreapi

import (
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// FoundTools collects the tools a run's plugin reads bound, by tool name, for
// the state file. A tool read more than once keeps its last binding. It is safe
// for the reads that run at once.
type FoundTools struct {
	mu   sync.Mutex
	rows map[string]model.Found
}

// note records that the read of tool bound f.
func (c *FoundTools) note(tool string, f model.Found) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rows == nil {
		c.rows = map[string]model.Found{}
	}
	c.rows[tool] = f
}

// states is the state file's row of each tool noted whose version is known,
// sorted by name, against the release's tested set (nil where there is none).
func (c *FoundTools) states(tested *model.Tested) []model.StateTool {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []model.StateTool
	for name, f := range c.rows {
		if row, ok := project.ToolRow(name, f, tested); ok {
			out = append(out, row)
		}
	}
	slices.SortFunc(out, func(a, b model.StateTool) int { return strings.Compare(a.Name, b.Name) })
	return out
}
