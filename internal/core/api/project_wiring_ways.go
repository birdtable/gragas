package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// lineWays are the tools whose line a build says, so that the line of their
// setting is not said beside it: a tool is wired one way. Those whose build
// answered a line are among them, and those whose build waits for its plugin's
// approval, whose line is said after it.
type lineWays map[string]bool

// take records that the line of tool is the build's to say; nil records none.
func (w *lineWays) take(tool string) {
	if w == nil {
		return
	}
	if *w == nil {
		*w = lineWays{}
	}
	(*w)[tool] = true
}

// NothingToAdd says whether the plan ended on a tool that is not served where
// the project lies: nothing is written, so there is no line to add.
func (c *Change) NothingToAdd() bool { return c.nothingToAdd }

// OneWayIn is w without the setting's line of each tool whose line a build
// says, as the change's plan found it. A tool whose plugin provides no build,
// and one whose build answered no line, keeps its setting's line.
func (c *Change) OneWayIn(w model.ProjectWiring) model.ProjectWiring {
	if c.nothingToAdd {
		w.Lines, w.Files = []model.WiringLine{}, nil
		return w
	}
	if c.ways == nil {
		return w
	}
	w.Lines = slices.DeleteFunc(slices.Clone(w.Lines), func(l model.WiringLine) bool {
		return l.Kind == model.WiringSetting && (*c.ways)[l.Tool]
	})
	return w
}
