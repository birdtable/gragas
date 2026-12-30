package coreapi

// The ways out explain's answer ends with: the tool's own suppression comment
// and the places of the pin an entry takes.

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// waiverHole stands in the suppression comment for the id the waiver will have.
const waiverHole = "<waiver id>"

// addWaysOut gives each entry of all that a rule holds the places it takes and
// its tool's suppression comment.
func (r *projectRead) addWaysOut(ctx context.Context, all []model.ObservedEntry) (err error) {
	// each tool's plugin, opened once for the answer; nil where it has none
	opened := map[string]port.Plugin{}
	defer func() {
		if x := closePlugins(opened); x != nil && err == nil {
			err = x
		}
	}()
	for i := range all {
		o := &all[i]
		if len(o.Rules) == 0 || r.ask.Plugins.Root == "" {
			continue
		}
		book, err := r.book()
		if err != nil {
			return err
		}
		for _, b := range boundIn(book, func(_ model.Rule, bd model.Binding) bool {
			if bd.Tool != o.Tool || bd.Target != o.Target || bd.Key != o.Key {
				return false
			}
			o.Takes = addPlacesOf(o.Takes, bd)
			return true
		}) {
			if o.Suppress, err = r.suppressionOf(ctx, book, opened, b.Tool, b.Key); err != nil {
				return err
			}
		}
		slices.Sort(o.Takes)
	}
	return nil
}

// closePlugins closes each plugin of opened, and is the first error of it.
func closePlugins(opened map[string]port.Plugin) (first error) {
	for tool, pl := range opened {
		if pl == nil {
			continue
		}
		if err := pl.Close(); err != nil && first == nil {
			first = fmt.Errorf("close the plugin of %s: %w", tool, err)
		}
	}
	return first
}

// addPlacesOf is takes with each place bd fills from, once.
func addPlacesOf(takes []string, bd model.Binding) []string {
	fills, ok := bd.Fills.(map[string]any)
	if !ok {
		return takes
	}
	for _, value := range fills {
		text, ok := value.(string)
		if place := link.PlaceNamed(text); ok && !slices.Contains(takes, place) {
			takes = append(takes, place)
		}
	}
	return takes
}

// suppressionOf is the line of tool's own that switches key off at one place,
// "" with no plugin or where its plugin gives no comment. The plugin it opens
// is kept in opened.
func (r *projectRead) suppressionOf(ctx context.Context, book model.Book, opened map[string]port.Plugin, tool, key string) (string, error) {
	pl, asked := opened[tool]
	if !asked {
		found, ok, err := pluginOf(ctx, r.ask.Plugins.Plugins, r.ask.Plugins.Root, tool, book.Identity.Tested)
		if err != nil {
			return "", err
		}
		if ok {
			pl = found
		}
		opened[tool] = pl
	}
	if pl == nil || pl.Manifest().Waive == nil {
		return "", nil
	}
	show := maskedShown(r.names)
	said, err := suppressionLine(map[string]port.Plugin{tool: pl}, model.Binding{Tool: tool, Key: key}, waiverHole, show)
	if err != nil {
		return "", err
	}
	return said(show), nil
}
