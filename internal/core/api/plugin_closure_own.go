package coreapi

// A manifest's config.project says that the plugin reads other files of the
// project beside its config, and approval shows a line for it. Without it, a
// read step may name the config's own file or the tool's built file, each in
// full, and nothing else. What is asked is judged and not what matches, so the
// answer is the same in every project and tells nothing of which files are
// there.

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// configOnly is what a read without config.project may name.
type configOnly struct {
	tool   string
	config string       // the config's glob, as the plugin is told it
	judge  *aboveConfig // judges the tool's built file
}

// heldToOwn refuses a read step that asks for another file of the project.
func (c closing) heldToOwn(read *plugin.Read) error {
	if c.own == nil || read == nil {
		return nil
	}
	names := read.Names != nil && *read.Names
	glob := read.Glob
	if !names && !strings.ContainsAny(glob, "*?") && (glob == c.own.config || c.ownBuilt(glob)) {
		return nil
	}
	return fmt.Errorf("the plugin of %s asks for %q, another file of the project, and its manifest does not say config.project: true: %w",
		c.own.tool, plugin.Shown(glob), port.ErrRefused)
}

// ownBuilt is whether glob is a path of a built file of the tool, in a scratch
// folder that has such a path: one of the project's shape, or of a config at
// its root.
func (c closing) ownBuilt(glob string) bool {
	return (c.dir == "" || c.above != nil) && project.PlacedTool(glob) == c.own.tool
}
