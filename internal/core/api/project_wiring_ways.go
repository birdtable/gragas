package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// lineWays are the tools whose line a build says, so that the line of their
// setting is not said beside it: a tool is wired one way. Those whose build
// answered a line are among them, with the lines, and those whose build waits
// for its plugin's approval, whose line is said after it.
type lineWays map[string][]model.WiringLine

// take records that the line of tool is the build's to say, and the lines it
// asks a person to add; nil records none.
func (w *lineWays) take(tool string, lines ...model.WiringLine) {
	if w == nil {
		return
	}
	if *w == nil {
		*w = lineWays{}
	}
	held := (*w)[tool]
	for _, l := range lines {
		if !slices.Contains(held, l) {
			held = append(held, l)
		}
	}
	(*w)[tool] = held
}

// NothingToAdd says whether the plan ended on a tool that is not served where
// the project lies: nothing is written, so there is no line to add.
func (c *Change) NothingToAdd() bool { return c.nothingToAdd }

// OneWayIn is w with the lines the builds ask a person to add, first, and
// without the setting's line of each tool whose line a build says, as the
// change's plan found it. A tool whose plugin provides no build,
// and one whose build answered no line, keeps its setting's line.
func (c *Change) OneWayIn(w model.ProjectWiring) model.ProjectWiring {
	if c.nothingToAdd {
		w.Lines, w.Files = []model.WiringLine{}, nil
		return w
	}
	if c.ways == nil {
		return c.filled.whole(c.filled.perPackage(w))
	}
	w.Lines = slices.DeleteFunc(slices.Clone(w.Lines), func(l model.WiringLine) bool {
		_, built := (*c.ways)[l.Tool]
		return c.none[l.Tool] || l.Kind == model.WiringSetting && built
	})
	var asked []model.WiringLine
	for _, tool := range slices.Sorted(maps.Keys(*c.ways)) {
		for _, l := range (*c.ways)[tool] {
			if !slices.Contains(w.Lines, l) {
				asked = append(asked, l)
			}
		}
	}
	w.Lines = slices.Concat(asked, w.Lines)
	w.Files = wholeAgain(w.Files, w.Lines)
	return c.filled.whole(c.filled.perPackage(w))
}
