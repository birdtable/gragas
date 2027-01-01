package coreapi

// The release's side of the comparison in explain: its files, with the pin's
// places filled by the code check fills them by.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// explainSide is the files of the release pinned a tool is held to, and why a
// binding of it waits for a place.
type explainSide struct {
	releaseSide
	waits map[waitingBinding]string
	// onlyHeld are the bindings check judges only where a config holds the
	// placed files, which explain does not ask.
	onlyHeld map[waitingBinding]bool
	// changed is the release's preset built with each value of the pin's change.
	changed *changedSides
}

// releaseSideOf is the release's side of tool, of the manifest m, as check
// makes it; empty with no release pinned.
func (r *projectRead) releaseSideOf(ctx context.Context, tool string, m plugin.Tool) (explainSide, error) {
	out := explainSide{waits: map[waitingBinding]string{}}
	if r.l.Pin.Version == "" {
		return out, nil
	}
	book, err := r.book()
	if err != nil {
		return out, err
	}
	got, _, err := releaseAtLock(ctx, r.p, r.l, r.ask)
	if err != nil {
		return out, err
	}
	out.presets, out.unlisted = releaseFilesOf(r.p.Tree, got.held, m)
	by := pluginTools{book: book, show: maskedShown(r.names), pinned: r.l.Pin.Places, given: r.given(book),
		modules: moduleImports(r.ask.Plugins.Dependencies, r.p.Tree, r.l.Root, r.l.Folder), placed: placedByTool(r.l),
		pinOut: pinLeftOut(book, r.l.Folder, project.TakeOf(r.l.Pin, book.Rules), r.l.Pin.Skips, dateOf(r.ask.Today))}
	fill, _ := by.placeFillOf(ctx, r.ask.Plugins, &got)
	if fill == nil {
		return out, nil
	}
	pl, found, err := pluginOf(ctx, r.ask.Plugins.Plugins, r.ask.Plugins.Root, tool, book.Identity.Tested)
	if err != nil || !found {
		return out, err
	}
	var bs []audit.Binding
	for _, b := range boundIn(book, func(_ model.Rule, bd model.Binding) bool { return bd.Tool == tool }) {
		for _, rule := range b.Rules {
			bs = append(bs, audit.Binding{Rule: string(rule), Tool: tool, Key: b.Key})
		}
	}
	out.apart = &apartSides{}
	fill.complete(ctx, r.p.Tree, got.held, pl, bs, out.releaseSide)
	if err := pl.Close(); err != nil {
		return out, fmt.Errorf("close the plugin of %s: %w", tool, err)
	}
	for w := range fill.waits {
		why := "it waits for a place of the pin, so gragas check does not judge it"
		if i := slices.IndexFunc(fill.rows, func(n model.NotChecked) bool { return strings.HasPrefix(n.Msg, w.rule+" ") }); i >= 0 {
			why = fill.rows[i].Msg
		}
		out.waits[w] = why
	}
	onlyHeldRows(fill.onlyHeld, out.waits)
	out.onlyHeld, out.changed = fill.onlyHeld, fill.changed[tool]
	return out, nil
}
