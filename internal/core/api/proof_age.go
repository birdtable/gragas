package coreapi

// Whether a cell of the grid is still proven on what the book is now. prove
// asks it of every cell before it keeps one (proof.Plan); check and release
// ask the same here, and run no tool to do so.

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// proofAge is what comparing the grid's cells with today's inputs came to.
type proofAge struct {
	// stale are the cells with a result whose inputs are not today's.
	stale map[model.CellKey]bool
	// noFile are the bindings, by text, that name a checker with no file.
	noFile map[string]bool
	// uncompared is why each tool's cells could not be compared, by tool.
	uncompared map[string]string
	// unknown is that reason at each cell it leaves uncompared.
	unknown map[model.CellKey]string
	// atBase are the settings of the cells proven at a base's value, each
	// with that value.
	atBase map[baseSetting]any
}

// agedCells compares the inputs of each cell that holds a result with the
// inputs prove would key it by now (inputsNow). A cell of a binding the book
// no longer has is left to the classifier, which reads it for none.
func agedCells(ctx context.Context, p port.Ports, root model.Root, rep BookReport, cells []model.Cell) (proofAge, error) {
	toolOf := map[string]string{}
	for _, r := range rep.Book.Rules {
		for _, b := range r.Bindings {
			toolOf[proof.BindingText(b.Ref(r.ID))] = b.Tool
		}
	}
	unfound, err := rep.unfoundBindings(p.Tree, root)
	if err != nil {
		return proofAge{}, err
	}
	held := slices.DeleteFunc(slices.Clone(cells), func(c model.Cell) bool { return toolOf[c.Binding] == "" || !hasResult(c) })
	if len(held) == 0 {
		return proofAge{noFile: unfound}, nil
	}
	versions := map[string][]string{}
	for _, c := range held {
		if t := toolOf[c.Binding]; !slices.Contains(versions[t], c.ToolVersion) {
			versions[t] = append(versions[t], c.ToolVersion)
		}
	}
	now, jobs, uncompared, err := inputsNow(ctx, p, root, rep, versions)
	if err != nil {
		return proofAge{}, err
	}
	out := proofAge{stale: map[model.CellKey]bool{}, noFile: unfound, uncompared: uncompared, unknown: map[model.CellKey]string{}, atBase: provenAtBase(p.Tree, jobs, held)}
	for _, c := range held {
		switch why, ok := uncompared[toolOf[c.Binding]]; {
		case unfound[c.Binding]:
			out.stale[c.Key()] = true
		case ok:
			out.unknown[c.Key()] = why
		case !slices.Contains(now[c.Key()], c.Inputs):
			out.stale[c.Key()] = true
		}
	}
	return out, nil
}

// inputsNow is the inputs each case of the tools of versions would be keyed
// by if prove ran now, built as Prove builds them: the pairs, the preset the
// tool's plugin writes, if it writes one, the bundle the lock names, the checkers' code, the
// linked packages and the way the engine judges. The versions are the cells'
// own and the level either of the two, so no tool is found or run. uncompared
// is why a tool of versions has none.
func inputsNow(ctx context.Context, p port.Ports, root model.Root, rep BookReport, versions map[string][]string) (now map[model.CellKey][]model.Digest, jobs []proof.Job, uncompared map[string]string, err error) {
	jobs, uncompared, err = jobsNow(ctx, p, root, rep, versions)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := markAtBase(ctx, p, root, rep.say, jobs); err != nil {
		return nil, nil, nil, err
	}
	return inputsOf(jobs), jobs, uncompared, nil
}

// jobsNow are the jobs of the tools of versions as prove would key them now,
// and why a tool of versions has none.
func jobsNow(ctx context.Context, p port.Ports, root model.Root, rep BookReport, versions map[string][]string) (jobs []proof.Job, uncompared map[string]string, err error) {
	book := rep.Book
	dir, err := p.Tree.OpenIn(root, rep.Dir)
	if err != nil {
		return nil, nil, fmt.Errorf("the rulebook's folder could not be opened: %w", err)
	}
	pairs, err := proof.LoadPairs(rep.say, p.Tree, p.FileNames, dir, book.Rules)
	if err != nil {
		return nil, nil, fmt.Errorf("load the proof pairs: %w", err)
	}
	served, refOf, noPreset, err := proveChoice(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			err = cerr
		}
	}()
	book, chain, checks, _, err := proveChain(ctx, p, checkerAsk{root: root, dir: dir, rep: rep, served: served, pairs: pairs.Pairs})
	if err != nil {
		return nil, nil, err
	}
	presets := maps.Clone(served)
	maps.DeleteFunc(presets, func(tool string, _ port.Plugin) bool { return noPreset[tool] })
	parts, err := checks.parts(ctx, p, root, book, chain, presets)
	if err != nil {
		return nil, nil, err
	}
	runnable, _ := withoutUnconfigurable(rep.say, book, noPreset, nil)
	jobs, unserved, err := parts.jobs(rep.say, runnable.Rules, pairs.Pairs, served, versions)
	if err != nil {
		return nil, nil, err
	}
	w := proveWriting{p: p, ask: ProveAsk{Root: root, Say: rep.say}, rep: rep, served: served, checks: checks, stuck: map[string]string{}}
	jobs = w.byName(jobs)
	if _, err := w.key(ctx, dir, refOf, jobs); err != nil {
		return nil, nil, err
	}
	for _, t := range unserved {
		if len(versions[t]) > 0 {
			w.stuck[t] = "no plugin here serves it"
		}
	}
	return jobs, w.stuck, nil
}

// inputsOf is the inputs of each case of jobs, at the job's level, or at
// either for a job that has none of its own.
func inputsOf(jobs []proof.Job) map[model.CellKey][]model.Digest {
	out := map[model.CellKey][]model.Digest{}
	for _, j := range jobs {
		for _, level := range levelsOf(j) {
			j.Level = level
			for _, c := range j.Cases {
				key := model.CellKey{Binding: proof.BindingText(c.Binding.Ref(c.Rule)), ToolVersion: j.Version}
				out[key] = append(out[key], proof.Inputs(j, c))
				if c.AtBase != nil {
					out[key] = append(out[key], proof.AtBaseInputs(j, c))
				}
			}
		}
	}
	return out
}

// The reasons a listing shows beside a cell it cannot show as it was written.
// They are words of the listing, not reasons the grid records.
const (
	shownStale      model.Reason = "older than what it was proven on"
	shownUncompared model.Reason = "age not compared"
)

// notCompared is the reason of a cell whose age was not compared, and why, without
// a login.
func notCompared(why string) model.Reason {
	return shownUncompared + ": " + model.Reason(sayNoLogin(why))
}

// shownCells is the cells as a listing shows them: a cell proven on other
// inputs than today's reads as not run, as check reads it, and one whose age
// could not be compared keeps its result and says so. A comparison that fails
// is said on every result, never an end of the listing.
func shownCells(ctx context.Context, p port.Ports, root model.Root, rep BookReport, cells []model.Cell) ([]model.Cell, error) {
	aged, err := agedCells(ctx, p, root, rep, cells)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out := slices.Clone(cells)
	for i, c := range out {
		switch {
		case !hasResult(c):
		case err != nil:
			out[i].Reason = notCompared(err.Error())
		case aged.stale[c.Key()]:
			out[i].Result, out[i].Reason = model.TruthNotRun, shownStale
		case aged.unknown[c.Key()] != "":
			out[i].Reason = notCompared(aged.unknown[c.Key()])
		}
	}
	return out, nil
}

// currentCells is the cells of cells that are not stale, for a release, and
// sets ask.aged.
func currentCells(ctx context.Context, p port.Ports, ask BundleAsk, rep BookReport, cells []model.Cell) ([]model.Cell, error) {
	aged, err := agedCells(ctx, p, ask.Root, rep, cells)
	if err != nil {
		return nil, err
	}
	if ask.aged != nil {
		*ask.aged = aged
	}
	return slices.DeleteFunc(cells, func(c model.Cell) bool { return aged.stale[c.Key()] }), nil
}

// versionsOf is the tool versions under which the binding of text has a cell
// that is stale, in order.
func (a proofAge) versionsOf(text string) []string {
	var out []string
	for key := range a.stale {
		if key.Binding == text {
			out = append(out, key.ToolVersion)
		}
	}
	slices.Sort(out)
	return out
}

// unavailable says, once a tool, that its cells' age was not compared and why,
// so no reader takes silence for up to date.
func (a proofAge) unavailable() []model.Unavailable {
	var out []model.Unavailable
	for _, t := range canon.SortedKeys(a.uncompared) {
		out = append(out, model.Unavailable{Name: "the age of " + t + "'s proofs", Reason: "not compared: " + a.uncompared[t]})
	}
	return out
}

// unproven is each binding that ships with no proof, or without one that is
// older than what it was proven on.
func unproven(b model.Bundle, aged proofAge) []string {
	var out []string
	for _, r := range b.Book.Rules {
		for _, x := range r.Bindings {
			if _, ok := b.Proofs[x.Ref(r.ID)]; !ok && x.Rung < model.MaxRung {
				out = append(out, fmt.Sprintf("%s ships a binding of %s with no proof", r.ID, x.Tool))
			}
			for _, v := range aged.versionsOf(proof.BindingText(x.Ref(r.ID))) {
				out = append(out, fmt.Sprintf("%s ships a binding of %s without its proof under %s %s, which is older than what it was proven on: gragas prove --apply", r.ID, x.Tool, x.Tool, v))
			}
		}
	}
	return out
}
