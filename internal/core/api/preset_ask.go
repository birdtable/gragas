package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// presetsAsked is what askPresets got: an answer or a failure for each tool it
// asked, in the order of the tools, and why the list ends early.
type presetsAsked struct {
	tools   []string
	answers []plugin.PresetResponse
	failed  []error
	unasked error
}

// askPresets asks each tool's plugin for its preset, side by side. Every
// request is made before a plugin is asked, since a request reads the book's
// tree; one that cannot be made ends the list at its tool, so a failure of a
// tool before it is still the one stated.
func askPresets(ctx context.Context, p port.Ports, root model.Root, served map[string]port.Plugin, shipped map[string][]link.Entry) presetsAsked {
	var a presetsAsked
	var reqs []plugin.PresetRequest
	for _, tool := range canon.SortedKeys(shipped) {
		req, err := presetRequest(p, root, tool, served[tool].Manifest(), shipped[tool])
		if err != nil {
			a.unasked = err
			break
		}
		a.tools, reqs = append(a.tools, tool), append(reqs, req)
	}
	a.answers = make([]plugin.PresetResponse, len(reqs))
	a.failed = make([]error, len(reqs))
	sideBySide(len(reqs), func(i int) {
		a.answers[i], a.failed[i] = served[a.tools[i]].Preset(ctx, reqs[i])
	})
	return a
}
