package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrNoPlugin is a read of a tool's config for which no plugin of the tool is
// installed. Release 1 ships no built-in adapter, so such a read is
// refused, never answered from a file the engine holds: the person installs a
// plugin of the tool, and the refusal says how.
var ErrNoPlugin = errors.New("no plugin is installed")

// noConfigRead and noCount are what cannot be done without a plugin of a tool.
const (
	noConfigRead = "its config cannot be read"
	noCount      = "its baseline file cannot be counted"
)

// noPluginFor is ErrNoPlugin for tool, with what cannot be done without one,
// and how the folder comes by a plugin of it.
func noPluginFor(tool, cannot string, way pluginWay) error {
	return fmt.Errorf("%w for %s, so %s; %s", ErrNoPlugin, tool, cannot, way.clause())
}

// unlockedPluginError is ErrNoPlugin in a run over a rulebook folder, in the words
// check says of such a tool: a plugin added on this machine would not be read.
type unlockedPluginError struct{ cannot string }

func (e unlockedPluginError) Error() string {
	return "no plugin the project's lock names reads this tool, so " + e.cannot
}

// Is makes e ErrNoPlugin, whose own words it does not say.
func (unlockedPluginError) Is(target error) bool { return target == ErrNoPlugin }

// noPresetPlugin is ErrNoPlugin for tools whose preset no installed plugin
// writes: none is installed, or the ones installed have no preset.
func noPresetPlugin(tools []string) error {
	return fmt.Errorf("%w that writes a preset for %s, so its preset cannot be written; install one with `gragas plugin add <folder>`", ErrNoPlugin, strings.Join(tools, ", "))
}

// pluginOf is the installed plugin that serves tool at root, opened, and
// whether there is one: the one chosenPlugins chooses for the tool, as the
// rank and the preset choose it. A plugin that fails to open is an error and
// no other answer is given in its place, and a refused plugin of any tool ends
// the read: a ref carries no tool and a refusal gives no manifest, so a
// refused plugin cannot be told from a tampered plugin of this tool (fail
// closed), and the person must hear of it. The rest are closed.
func pluginOf(ctx context.Context, plugins port.Plugins, root model.Root, tool string, tested *model.Tested) (port.Plugin, bool, error) {
	chosen, err := chosenPlugins(ctx, plugins, root, tested)
	if err != nil {
		return nil, false, err
	}
	pl, found := chosen[tool]
	delete(chosen, tool)
	if err := closePresetPlugins(chosen); err != nil {
		if found {
			err = errors.Join(err, pl.Close())
		}
		return nil, false, err
	}
	return pl, found, nil
}
