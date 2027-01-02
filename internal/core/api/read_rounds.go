package coreapi

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// laidRead is a config read once its scratch folder is made: what was laid in
// it, and what its steps are asked with.
type laidRead struct {
	target    plugin.Target
	name, dir string
	files     []model.File
	configs   []plugin.Config
	sent      []string
	floor     plugin.Level
	scratch   model.Scratch
	links     depLinks
	above     *aboveConfig
}

// rounds runs the read's rounds and its entries call. A print of a read made
// before takes what that one printed and starts no tool; it answers no entry.
func (r pluginRead) rounds(ctx context.Context, p port.Plugin, tool string, steps port.StepRunner, l laidRead) (plugin.EntriesResponse, error) {
	var untracked error
	r.untracked = &untracked
	m := p.Manifest()
	request := plugin.PlanRequest{ToolVersion: steps.Tool().Version, Config: l.configs, Target: l.target}
	kept := r.keptAt(m, steps.Tool(), request, l)
	if kept != nil && r.printed != nil {
		kept.taking.Lock()
		defer kept.taking.Unlock()
		if err := ctx.Err(); err != nil {
			return plugin.EntriesResponse{}, fmt.Errorf("%s could not read the config: %w", tool, err)
		}
		if ran, ok := r.stillKept(ctx, steps, m, l, kept); ok {
			r.keep(ran)
			return plugin.EntriesResponse{}, nil
		}
		untracked = nil
	}
	var record madeRead
	var unknown bool
	noted := r.mirroredIn(steps, m, l)
	if kept != nil {
		noted = r.noting(steps, m, l, &record, &unknown)
	}
	runner := noting{together{noted, steps}, &runsSeen{}}
	request.Scratch = &l.scratch.Dir
	got, ran, err := plugins.EntriesRun(ctx, p, runner, request, l.sent...)
	if err != nil {
		return plugin.EntriesResponse{}, runner.seen.blockMayBe(ctx, r.sandbox.Floor(), fmt.Errorf("%s could not read the config: %w%s", tool, l.links.saidOf(r.tree, r.root, untrackedOver(ctx, err, untracked)), steps.LeftOut()))
	}
	r.keep(ran)
	if kept != nil && !unknown && good(ran) {
		record.ran = slices.Clone(ran)
		r.prints.keep(kept, &record)
	}
	got.Held = heldOfRoot(r.placed, l.sent, got.Held)
	return got, nil
}

// keptAt is where this read is kept, nil for one that is not: one whose
// plugin is handed no print, one whose tool runs in the project beside a
// placed file, or one that loads through a folder of which it is not known
// where it leads.
func (r pluginRead) keptAt(m plugin.Tool, tool model.Found, request plugin.PlanRequest, l laidRead) *keptRead {
	_, placed := project.PlacedIn(l.name)
	if r.prints == nil || !keepsPrints(m) || placed && !r.project || !leadsInPlace(r.tree, r.root, l.links) {
		return nil
	}
	key := readKey{manifest: m, tool: tool, request: request, files: l.files, level: l.scratch.Level, floor: l.floor,
		root: r.root, asked: r.asked, name: l.name, dir: l.dir, project: r.project, linked: l.links,
		linkedIn: []string{l.scratch.Linked}, linkedUp: l.scratch.LinkedAbove}
	if slices.Contains(m.Needs, plugin.FeaturePlacedHeld) {
		key.placed = l.sent
	}
	d, ok := key.digest()
	if !ok {
		return nil
	}
	return r.prints.at(d)
}

// mirroredIn is mirrored over a laid read.
func (r pluginRead) mirroredIn(steps port.StepRunner, m plugin.Tool, l laidRead) plugins.Runner {
	return r.mirrored(steps, m, l.name, l.dir, model.Root(l.scratch.Dir), l.above)
}

// noting is the read's mirrored runner, writing to into what it reads.
func (r pluginRead) noting(steps port.StepRunner, m plugin.Tool, l laidRead, into *madeRead, unknown *bool) plugins.Runner {
	if r.writer != nil {
		r.writer = copying{r.writer, into, unknown}
	}
	return recording{r.mirroredIn(steps, m, l), into, unknown}
}

// stillKept is what kept's read printed, where its read steps, run again over
// the project as it is now, read what they read then.
func (r pluginRead) stillKept(ctx context.Context, steps port.StepRunner, m plugin.Tool, l laidRead, kept *keptRead) ([]plugin.Result, bool) {
	was := r.prints.madeOf(kept)
	if was == nil {
		return nil, false
	}
	var now madeRead
	var unknown bool
	if !stillReads(ctx, r.noting(steps, m, l, &now, &unknown), was, &now) || unknown {
		return nil, false
	}
	return slices.Clone(was.ran), true
}
