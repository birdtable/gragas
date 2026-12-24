package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// fill merges into the files from places what the pin's places complete: the
// entries a release's preset could not hold, or holds unfilled. A tool none of
// whose bindings names a place the pin names is left as the release ships it,
// so a project that names none needs no plugin for this.
func (o ownSettings) fill(ctx context.Context, from toPlace, book model.Book, pinned map[string]any) (_ toPlace, err error) {
	filled, err := o.filledEntries(ctx, from, book, pinned)
	if err != nil {
		return toPlace{}, &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say)}
	}
	if len(filled) == 0 {
		return from, nil
	}
	chosen, err := chosenPlugins(ctx, o.plugins, o.at, from.tested)
	if err != nil {
		if next, ok := PluginNext(err); ok {
			return toPlace{}, &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say), Hint: next}
		}
		return toPlace{}, &maskedError{err: err, text: saidSentence(err.Error(), o.say)}
	}
	defer func() { err = errors.Join(err, closePresetPlugins(chosen)) }()
	from.files = slices.Clone(from.files)
	for _, f := range filled {
		pl, found := chosen[f.tool]
		if !found {
			return toPlace{}, &apply.NotReadyError{Hint: "gragas plugin add <folder>",
				Reason: "no plugin is installed for " + o.say(f.tool) + ", so the places the pin names cannot be written into the file the release places"}
		}
		if err := o.fillOne(ctx, pl, f.entries, &from); err != nil {
			return toPlace{}, err
		}
	}
	return from, nil
}

// filledTool is one placed tool's entries with the pin's places filled.
type filledTool struct {
	tool    string
	entries []link.Entry
}

// filledEntries are, for each tool from places a file for, the entries to merge
// into it: none for a tool no binding of which names a place the pin names.
func (o ownSettings) filledEntries(ctx context.Context, from toPlace, book model.Book, pinned map[string]any) ([]filledTool, error) {
	if len(pinned) == 0 {
		return nil, nil
	}
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return nil, err
	}
	chain, err := presetChain(ctx, port.Ports{Plugins: o.plugins}, o.at, book)
	if err != nil {
		return nil, fmt.Errorf("the places were not filled: %w", err)
	}
	var out []filledTool
	var seen []string
	for _, file := range from.files {
		tool := file.Tool
		if slices.Contains(seen, tool) {
			continue
		}
		seen = append(seen, tool)
		entries, _ := f.entries(chain, func(_ model.RuleID, bd model.Binding) bool {
			return bd.Tool == tool && bd.Rung < model.MaxRung && bd.Key != ""
		})
		if !namesPinned(entries, pinned) {
			continue
		}
		done, err := link.Complete(entries, f.places, slices.Contains(book.Identity.HandWrittenPresets, tool), f.onTrial)
		if err != nil {
			return nil, errors.New("the preset of " + tool + " could not be completed with the project's places: " + err.Error())
		}
		if len(done.Entries) > 0 {
			out = append(out, filledTool{tool, done.Entries})
		}
	}
	return out, nil
}

// namesPinned is whether a binding of entries fills a spot with a place pinned
// names.
func namesPinned(entries []link.Entry, pinned map[string]any) bool {
	return slices.ContainsFunc(entries, func(e link.Entry) bool {
		return slices.ContainsFunc(e.Bound, func(b link.Bound) bool {
			return slices.ContainsFunc(placeIDs(b.Binding.Fills), func(id string) bool {
				_, named := pinned[id]
				return named
			})
		})
	})
}

// placeIDs are the places fills names, a group by its set.
func placeIDs(fills any) []string {
	lines, ok := fills.(map[string]any)
	if !ok {
		return nil
	}
	var ids []string
	for _, v := range lines {
		if text, ok := v.(string); ok {
			id, _, _ := strings.Cut(strings.TrimPrefix(text, "!"), ".")
			ids = append(ids, id)
		}
	}
	return ids
}

// fillOne merges entries into the file the release places for pl's tool.
func (o ownSettings) fillOne(ctx context.Context, pl port.Plugin, entries []link.Entry, to *toPlace) error {
	m := pl.Manifest()
	if m.Merge == nil {
		return &apply.NotReadyError{Reason: "the plugin of " + o.say(m.Tool) + " merges nothing, so the places the pin names cannot be written into the file the release places"}
	}
	presets := map[string][]byte{}
	for _, f := range to.files {
		if f.Tool == m.Tool {
			presets[f.Name] = f.Data
		}
	}
	text, err := completedPreset(ctx, pl, presets, entries)
	if err != nil {
		why := "the places the pin names were not written into the file placed for " + m.Tool + ": " + err.Error()
		return &maskedError{err: err, text: saidSentence(why, o.say)}
	}
	for i, f := range to.files {
		if f.Tool == m.Tool && f.Name == m.Merge.File {
			to.files[i].Data = []byte(text)
		}
	}
	return nil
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
