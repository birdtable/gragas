package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// toldOwn is served with each plugin that takes checker code told where the
// rulebook's own stands, as a proof tells it (tellCheckers): the checkers
// listed declares that are not taken from another rulebook. Nothing is read of
// the code, so a preset is built before the checker is.
func toldOwn(served map[string]port.Plugin, book model.Book, listed []model.Checker) map[string]port.Plugin {
	rulebook := book.Identity.Name
	if !release.PackageName(rulebook) {
		return served
	}
	sent, takes := map[string]model.Digest{}, map[string]plugin.Tool{}
	for _, d := range listed {
		if d.From == "" {
			sent[d.Name] = ""
		}
	}
	for tool, pl := range served {
		if m := pl.Manifest(); slices.Contains(m.Needs, plugin.FeatureEntryChecker) {
			takes[tool] = m
		}
	}
	told := maps.Clone(served)
	tellCheckers(told, book.Rules, rulebook, sent, takes)
	return told
}
