package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// switches is the boolean options of each tool's presets, by tool, each once, in
// order: one is the keys of chain's book bound one way, true or false, and both
// those bound each way by two rules or parts.
func switches(book model.Book, chain model.Chain, served map[string]port.Plugin) (one, both map[string][]string) {
	by, _ := shippableBy(book, chain, served)
	one, both = map[string][]string{}, map[string][]string{}
	for tool, es := range by {
		var bindings []model.Binding
		for _, e := range es {
			bindings = append(bindings, e.Binding)
		}
		one[tool], both[tool] = splitSwitches(bindings)
	}
	return one, both
}

// splitSwitches is the keys of bindings bound a boolean, each once, in order: one
// those bound one way, both those bound true and false.
func splitSwitches(bindings []model.Binding) (one, both []string) {
	bound := map[string]map[bool]bool{}
	for _, b := range bindings {
		if v, ok := b.Value.(bool); ok {
			if bound[b.Key] == nil {
				bound[b.Key] = map[bool]bool{}
			}
			bound[b.Key][v] = true
		}
	}
	for _, k := range slices.Sorted(maps.Keys(bound)) {
		if len(bound[k]) == 1 {
			one = append(one, k)
		} else {
			both = append(both, k)
		}
	}
	return one, both
}

// flipped is book with every boolean binding of tool to a key of flip given the
// other value.
func flipped(book model.Book, tool string, flip []string) model.Book {
	book.Rules = slices.Clone(book.Rules)
	for i := range book.Rules {
		bs := slices.Clone(book.Rules[i].Bindings)
		for k := range bs {
			v, ok := bs[k].Value.(bool)
			if ok && bs[k].Tool == tool && slices.Contains(flip, bs[k].Key) {
				bs[k].Value = !v
			}
		}
		book.Rules[i].Bindings = bs
	}
	return book
}

// switched writes a job's config with options flipped, by the plugins' own
// preset over the book with those values the other way: nothing is asked of a
// plugin that a preset does not ask already.
func switched(p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) proof.Switched {
	return func(ctx context.Context, j proof.Job, flip []string) ([]model.File, error) {
		only := map[string]port.Plugin{j.Tool: served[j.Tool]}
		gen, err := generatePresets(ctx, p, root, flipped(book, j.Tool, flip), chain, only)
		if err != nil {
			return nil, uncountedRefusal(err)
		}
		var cfg []model.File
		for _, f := range gen.Files {
			if f.Tool == j.Tool {
				cfg = append(cfg, f.File)
			}
		}
		return cfg, nil
	}
}

// uncountedRefusal is err, matching proof.ErrOutput where it is a plugin's
// refusal of the switched preset: that leaves one case uncounted, and does not
// end a run whose other cases need no such preset.
func uncountedRefusal(err error) error {
	if _, ok := errors.AsType[*presetsRefused](err); ok {
		return fmt.Errorf("%w: %w", proof.ErrOutput, err)
	}
	return err
}
