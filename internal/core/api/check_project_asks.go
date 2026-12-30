package coreapi

// The call of a plugin's compare: what check and a plan each ask it with.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// comparedBy is pl's answer to req.
func comparedBy(ctx context.Context, pl port.Plugin, req plugin.CompareRequest) (plugin.CompareResponse, error) {
	if pl == nil {
		return plugin.CompareResponse{}, errors.New("no plugin is installed for it")
	}
	m := pl.Manifest()
	if !slices.Contains(m.Provides, plugin.OpCompare) {
		return plugin.CompareResponse{}, errors.New("its plugin compares nothing")
	}
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil || vr.Lower.Version == "" {
		return plugin.CompareResponse{}, errors.New("the manifest's tool_versions names no version to compare for")
	}
	req.ToolVersion = vr.Lower.Version
	got, err := pl.Compare(ctx, req)
	if err != nil {
		return got, err
	}
	if file, ok := unhanded(req, got); ok {
		return plugin.CompareResponse{}, fmt.Errorf("the plugin %s names %s, which it was not given", m.Name, plugin.Shown(file))
	}
	return got, nil
}

// unhanded is a file got names that is none of those req hands over.
func unhanded(req plugin.CompareRequest, got plugin.CompareResponse) (string, bool) {
	given := map[string]bool{}
	for _, f := range slices.Concat(req.Built, req.Own) {
		given[f.Path] = true
	}
	for _, l := range got.Lines {
		if !given[l.File] {
			return l.File, true
		}
	}
	for _, u := range slices.Concat(got.Unread, got.Unseen) {
		if !given[u.File] {
			return u.File, true
		}
	}
	return "", false
}

// compared is the comparison of tool's lines, and false where there is none.
func (w weakerLines) compared(ctx context.Context, c *placedCheck, tool string) (plugin.CompareResponse, plugin.CompareRequest, bool) {
	var none plugin.CompareResponse
	var built []project.PlaceFile
	keeps := false
	for _, f := range w.from.files {
		if f.Tool == tool {
			built = append(built, f)
			keeps = keeps || f.Own != ""
		}
	}
	rows := len(c.out.NotChecked)
	linters, all := c.linterFiles(tool, built)
	if !all {
		w.notCompared(tool, errors.New(c.out.NotChecked[rows].Msg))
	}
	if !keeps && len(linters) == 0 {
		w.nothingToCompare(tool)
		return none, plugin.CompareRequest{}, false
	}
	req, _, err := c.compareRequest(ctx, tool, built, linters)
	if err != nil {
		w.notCompared(tool, err)
		return none, req, false
	}
	chosen, err := chosenPlugins(ctx, w.own.plugins, w.own.at, w.from.tested)
	if err != nil {
		w.notCompared(tool, err)
		return none, req, false
	}
	// a plugin that is handed what the tool prints is not asked here, where
	// nothing runs the tool: check asks it
	pl := chosen[tool]
	asked := pl != nil && slices.Contains(pl.Manifest().Needs, plugin.FeatureBuiltResults)
	if asked {
		pl, err = nil, errors.New("check asks it")
	}
	var got plugin.CompareResponse
	if err == nil {
		got, err = comparedBy(ctx, pl, req)
	}
	if closed := closePresetPlugins(chosen); err != nil || closed != nil {
		switch {
		case len(req.Own) == 0:
			w.nothingToCompare(tool)
		case !asked:
			// a tool only check asks has no line the record could hold
			w.notCompared(tool, errors.Join(err, closed))
		}
		return none, req, false
	}
	if w.seen != nil {
		w.seen.read(tool, req, got)
	}
	return got, req, true
}

// notCompared notes that the lines of tool were not all seen, and why.
func (w weakerLines) notCompared(tool string, why error) {
	if w.seen != nil {
		w.seen.fail(tool, why.Error())
	}
}

// nothingToCompare notes that tool has no file of the project's to compare. A
// tool whose lines cannot be recorded is not named: it would stay without them
// once they can.
func (w weakerLines) nothingToCompare(tool string) {
	if w.seen != nil && w.from.recordable(tool) {
		w.seen.ran(tool)
	}
}

// recordable says whether the record of weaker lines can hold tool's: its
// plugin compares without what the tool prints, and says where the project's
// lines are.
func (p toPlace) recordable(tool string) bool {
	m := p.manifests[tool]
	return slices.Contains(m.Provides, plugin.OpCompare) && !slices.Contains(m.Needs, plugin.FeatureBuiltResults) &&
		(len(p.linters[tool]) > 0 || p.owns[tool] != "")
}
