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

// compared are the answers of the comparison of tool's lines, none where there
// is none.
func (w weakerLines) compared(ctx context.Context, c *placedCheck, tool string) []compared {
	built, keeps := w.placedFor(tool)
	rows := len(c.out.NotChecked)
	configs, all := c.linterConfigs(tool, slices.Concat(built, w.from.rooted))
	linters := filesOf(configs)
	if !all {
		w.short(c, tool, rows)
	}
	if !keeps && len(linters) == 0 {
		w.nothingToCompare(tool)
		return nil
	}
	req, own, err := c.compareRequest(ctx, tool, built, linters)
	if err != nil {
		w.notCompared(tool, err)
		return nil
	}
	chosen, err := chosenPlugins(ctx, w.own.plugins, w.own.at, w.from.tested)
	if err != nil {
		w.notCompared(tool, err)
		return nil
	}
	// a plugin that is handed what the tool prints is asked only where the plan
	// runs the tool, and no tool is run for a project with no file of its own
	pl := chosen[tool]
	if printedBy(pl) {
		if w.run == nil || len(req.Own) == 0 {
			w.notRun(tool, len(req.Own) > 0, closePresetPlugins(chosen))
			return nil
		}
		pl = c.ask.Plugins.Reads.once(pl)
	}
	rows = len(c.out.NotChecked)
	answers, whole, err := c.answersOf(ctx, tool, pl, req, own, configs)
	if closed := closePresetPlugins(chosen); err != nil || closed != nil {
		if len(req.Own) == 0 {
			w.nothingToCompare(tool)
		} else {
			w.notCompared(tool, errors.Join(err, closed))
		}
		return nil
	}
	// a tool with a folder that was not compared is not named in the record
	if !whole {
		w.short(c, tool, rows)
	}
	w.read(tool, answers)
	return answers
}

// placedFor are the files the release places for tool, and whether one of them
// takes the project's own lines.
func (w weakerLines) placedFor(tool string) (built []project.PlaceFile, keeps bool) {
	for _, f := range w.from.files {
		if f.Tool == tool {
			built = append(built, f)
			keeps = keeps || f.Own != ""
		}
	}
	return built, keeps
}

// short notes why not every file of tool was compared: what c's first row
// after the first rows says, where there is one.
func (w weakerLines) short(c *placedCheck, tool string, rows int) {
	if len(c.out.NotChecked) > rows {
		w.notCompared(tool, errors.New(c.out.NotChecked[rows].Msg))
	}
}

// notRun notes a tool that is compared by what it prints and was not run, own
// saying whether the project has a file of it and closed what closing the
// plugins ended on.
func (w weakerLines) notRun(tool string, own bool, closed error) {
	switch {
	case !own:
		w.nothingToCompare(tool)
	case closed != nil:
		w.notCompared(tool, closed)
	default:
		w.comparedLater(tool)
	}
}

// read notes the answers of a comparison of tool that ran.
func (w weakerLines) read(tool string, answers []compared) {
	if w.seen == nil {
		return
	}
	for _, a := range answers {
		w.seen.read(tool, plugin.CompareRequest{Own: a.files}, a.got)
	}
	if len(answers) == 0 {
		w.seen.ran(tool)
	}
}

// comparedLater notes that the lines of tool wait for an upgrade, which runs
// the tool.
func (w weakerLines) comparedLater(tool string) {
	if w.seen != nil {
		w.seen.later = append(w.seen.later, tool)
	}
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
// plugin compares, and says where the project's lines are.
func (p toPlace) recordable(tool string) bool {
	m := p.manifests[tool]
	return slices.Contains(m.Provides, plugin.OpCompare) && (len(p.linters[tool]) > 0 || p.owns[tool] != "")
}
