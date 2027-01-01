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
// rulebook's own stands, as a proof tells it (proveCheckers.tell): the checkers
// listed declares that are not taken from another rulebook. Nothing is read of
// the code, so a preset is built before the checker is.
func toldOwn(served map[string]port.Plugin, book model.Book, listed []model.Checker) map[string]port.Plugin {
	c := proveCheckers{rulebook: book.Identity.Name, sent: map[string]model.Digest{}, takes: map[string]plugin.Tool{}}
	if !release.PackageName(c.rulebook) {
		return served
	}
	for _, d := range listed {
		if d.From == "" {
			c.sent[d.Name] = ""
		}
	}
	for tool, pl := range served {
		if m := pl.Manifest(); slices.Contains(m.Needs, plugin.FeatureEntryChecker) {
			c.takes[tool] = m
		}
	}
	told := maps.Clone(served)
	c.tell(told, book.Rules)
	return told
}
