package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// servedAt is whether bd is at one of targets, those its plugin's manifest
// lists. An entry at another is left out, as a release leaves it out.
func servedAt(targets []plugin.Target, bd model.Binding) bool {
	return slices.Contains(targets, plugin.Target(bd.Target))
}

// heldPlaces reports whether lock, read from file, holds a placed file, and
// stops where the project has no lock.
func heldPlaces(lock *model.LockRecord, file string) (bool, error) {
	if lock == nil {
		return false, &model.PresetStop{Word: model.NotReady, Why: "the project has no " + file + ", which holds each placed file by its digest", Next: "gragas init"}
	}
	return slices.ContainsFunc(lock.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) }), nil
}

// inputOf is the file at name as a plan's input, with no digest for one that
// is not there.
func inputOf(tree port.Tree, root model.Root, name string) (model.Input, error) {
	data, err := tree.Read(root, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return model.Input{Path: name}, nil
	case err != nil:
		return model.Input{}, fmt.Errorf("%s could not be read: %w", name, err)
	}
	return model.Input{Path: name, Digest: apply.DigestBytes(data)}, nil
}

// name gives e the rules behind it, each once, and puts it on trial where all
// of them are: a build is given no entry that names no rule.
func (f *placeFill) name(e *link.Entry) {
	e.Rules, e.Trial = nil, true
	for _, b := range e.Bound {
		e.Rules = append(e.Rules, b.Rule)
		e.Trial = e.Trial && f.onTrial(b.Rule)
	}
	slices.Sort(e.Rules)
	e.Rules = slices.Compact(e.Rules)
}

// released are the entries of m's tool that the book ships at the targets m
// names, as the places leave them, and what was said of the places. A
// project's build and check's rebuild both take them from here.
func (f *placeFill) released(chain model.Chain, m plugin.Tool) ([]link.Entry, link.Completed, error) {
	served := make([]model.TargetType, len(m.Targets))
	for i, t := range m.Targets {
		served[i] = model.TargetType(t)
	}
	by, _ := link.Shippable(f.book, chain, func(t string) bool { return t == m.Tool },
		func(string) ([]model.TargetType, bool) { return served, true })
	all := slices.DeleteFunc(by[m.Tool], func(e link.Entry) bool { return e.Binding.Key == "" })
	entries, done, err := link.Released(all, f.places, slices.Contains(f.book.Identity.HandWrittenPresets, m.Tool), f.onTrial)
	if err != nil {
		return nil, done, fmt.Errorf("the entries of %s: %w", m.Tool, err)
	}
	return entries, done, nil
}

// tellOf tells of done what concerns a rule of bs, and keeps what waits.
func (f *placeFill) tellOf(tool string, bs []audit.Binding, done link.Completed) {
	ours := func(id model.RuleID) bool {
		return slices.ContainsFunc(bs, func(b audit.Binding) bool { return b.Rule == string(id) && b.Tool == tool })
	}
	for _, w := range done.Waits {
		if ours(w.Rule) {
			f.waits[waitingBinding{string(w.Rule), tool, w.Key}] = true
			f.tell(w.Rule, link.Filled{Waits: w.Places})
		}
	}
	for _, e := range done.Everywhere {
		if ours(e.Rule) {
			f.tell(e.Rule, link.Filled{Everywhere: e.Places})
		}
	}
	for _, e := range done.Omitted {
		if ours(e.Rule) {
			f.tell(e.Rule, link.Filled{Omitted: e.Places})
		}
	}
	for _, e := range done.Lets {
		if ours(e.Rule) {
			f.tell(e.Rule, link.Filled{Lets: e.Places})
		}
	}
}
