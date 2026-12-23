package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// switches is the options each tool's presets have on, by tool, each once, in
// order: the entries of chain's book whose value is true.
func switches(book model.Book, chain model.Chain, served map[string]port.Plugin) map[string][]string {
	by, _ := shippableBy(book, chain, served)
	out := map[string][]string{}
	for tool, es := range by {
		for _, e := range es {
			if on, ok := e.Binding.Value.(bool); ok && on {
				out[tool] = append(out[tool], e.Binding.Key)
			}
		}
		slices.Sort(out[tool])
		out[tool] = slices.Compact(out[tool])
	}
	return out
}

// switchedOff is book with every binding of tool to a key of off, on until
// then, given the value false.
func switchedOff(book model.Book, tool string, off []string) model.Book {
	book.Rules = slices.Clone(book.Rules)
	for i := range book.Rules {
		bs := slices.Clone(book.Rules[i].Bindings)
		for k := range bs {
			on, ok := bs[k].Value.(bool)
			if ok && on && bs[k].Tool == tool && slices.Contains(off, bs[k].Key) {
				bs[k].Value = false
			}
		}
		book.Rules[i].Bindings = bs
	}
	return book
}

// switched writes a job's config with options off, by the plugins' own preset
// over the book with those values false: nothing is asked of a plugin that a
// preset does not ask already.
func switched(p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) proof.Switched {
	return func(ctx context.Context, j proof.Job, off []string) ([]model.File, error) {
		only := map[string]port.Plugin{j.Tool: served[j.Tool]}
		gen, err := generatePresets(ctx, p, root, switchedOff(book, j.Tool, off), chain, only)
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
