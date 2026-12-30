package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// proofJudged is what is wrong with the proof of rep's bindings in cells, by
// the one classifier of the grid (proof.ClassifyAged), each finding placed at
// its rule's line: check in a rulebook lists them, and prove ends on them.
// stale are the cells whose inputs are not today's and noFile the bindings of
// a checker with no file (agedCells).
func proofJudged(rep BookReport, cells []model.Cell, stale map[model.CellKey]bool, noFile, noPreset map[string]bool) []model.GateFinding {
	found := proof.ClassifyAged(rep.say, rep.Book, cells, stale, noFile, noPreset)
	for i, f := range found {
		if at, ok := rep.sites[f.Entity]; ok {
			found[i].File, found[i].Line = at.File, at.Line
		}
	}
	return found
}

// proveWord is the word a grid of cells ends with, what it is about, and the
// findings behind it: findings when the classifier finds any, done when it
// finds none (S23).
func proveWord(rep BookReport, cells []model.Cell, noPreset map[string]bool) (model.Word, string, []model.GateFinding) {
	found := proofJudged(rep, cells, nil, nil, noPreset)
	if len(found) == 0 {
		return model.Done, "", nil
	}
	return model.Findings, model.Plural(len(found), "proof finding"), found
}

// withoutUnconfigurable is book without the bindings prove cannot configure,
// those of a tool of noPreset that need a config, so that none has a case or
// keeps a cell; said names each of the chosen rules', with why.
func withoutUnconfigurable(say proof.Say, book model.Book, noPreset map[string]bool, chosen map[model.RuleID]bool) (runnable model.Book, said []string) {
	runnable = book
	runnable.Rules = slices.Clone(book.Rules)
	for i, r := range runnable.Rules {
		runnable.Rules[i].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(b model.Binding) bool {
			cannot := b.Rung < model.MaxRung && noPreset[b.Tool] && proof.NeedsConfig(b)
			if cannot && (chosen == nil || chosen[r.ID]) {
				said = append(said, fmt.Sprintf("%s (%s %s): %s", r.ID, b.Tool, b.Key, proof.NoConfigSays(say, b.Tool)))
			}
			return cannot
		})
	}
	return runnable, said
}

// joinNames is names, comma-separated, or "none".
func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
