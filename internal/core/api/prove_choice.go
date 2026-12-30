package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// proveChoice is the plugins prove runs, by tool, with the ref each was opened
// by: of each tool the one chosenPlugins chooses, where it writes a preset or
// answers findings. noPreset are the tools of those with no preset, which are
// run with no config. The caller closes each.
func proveChoice(ctx context.Context, p port.Ports, root model.Root, tested *model.Tested) (served map[string]port.Plugin, refOf map[string]model.PluginRef, noPreset map[string]bool, err error) {
	served, refOf, err = choosePlugins(ctx, p.Plugins, root, tested)
	if err != nil {
		return nil, nil, nil, err
	}
	noPreset = map[string]bool{}
	for _, tool := range canon.SortedKeys(served) {
		m := served[tool].Manifest()
		if m.Build != nil {
			continue
		}
		if slices.Contains(m.Provides, plugin.OpFindings) {
			noPreset[tool] = true
			continue
		}
		pl := served[tool]
		delete(served, tool)
		delete(refOf, tool)
		if err := pl.Close(); err != nil {
			return nil, nil, nil, errors.Join(fmt.Errorf("the plugin of %s could not be closed: %w", tool, err), closePresetPlugins(served))
		}
	}
	return served, refOf, noPreset, nil
}

// givingFindings is the plugins of served that a proof run asks for findings,
// and why the pairs of each other tool the book binds are left unrun. A plugin
// that writes a preset and gives no findings has nothing to say of an example,
// so its tool is not looked for, no case of it runs and no cell is made.
func givingFindings(book model.Book, served map[string]port.Plugin) (asked map[string]port.Plugin, left map[string]string) {
	asked, left = map[string]port.Plugin{}, map[string]string{}
	bound := boundTools(book)
	for tool, pl := range served {
		m := pl.Manifest()
		if slices.Contains(m.Provides, plugin.OpFindings) {
			asked[tool] = pl
		} else if bound[tool] {
			left[tool] = "its plugin " + m.Name + " gives no findings, so no run judges its examples"
		}
	}
	return asked, left
}

// toolsWithNoPreset are the noPreset of proveChoice, the plugins closed again.
func toolsWithNoPreset(ctx context.Context, p port.Ports, root model.Root, tested *model.Tested) (map[string]bool, error) {
	served, _, noPreset, err := proveChoice(ctx, p, root, tested)
	if err != nil {
		return nil, err
	}
	return noPreset, closePresetPlugins(served)
}
