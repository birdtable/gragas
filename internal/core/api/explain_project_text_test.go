package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// readOfPreset is a project read over an index of the given preset, with no ports:
// what the texts and links of an observation are made from.
func readOfPreset(docs, explorer string, preset ...project.IndexBinding) *projectRead {
	return &projectRead{idx: project.Index{Preset: preset, DocsURL: docs, ExplorerURL: explorer}}
}

// indexEntry is a preset entry of golangci-lint's config that rule holds at key.
func indexEntry(rule, key string) project.IndexBinding {
	return project.IndexBinding{Rule: rule, Tool: "golangci-lint", Target: "config", Key: key, Severity: "error", Value: true, Layer: "base", Decision: "d1"}
}

func TestAnUnmappedEntryNamesItsTool(t *testing.T) {
	t.Parallel()
	r := readOfPreset("", "")
	got := r.observed("golangci-lint", model.TargetType("config"), model.Observation{Key: "linters.x", Word: model.ObservedUnmapped})
	want := "unmapped: no rule explains this entry (golangci-lint)"
	if got.Text != want || len(got.Rules) != 0 || got.Page != "" || got.Explorer != "" {
		t.Errorf("text %q, rules %v, links %q %q; want %q with none", got.Text, got.Rules, got.Page, got.Explorer, want)
	}
}

func TestLinksAppearOnlyWhereTheIdentityGivesBaseAddresses(t *testing.T) {
	t.Parallel()
	b := indexEntry("go.errors.1", "linters.errcheck")
	o := model.Observation{Key: "linters.errcheck", Word: model.ObservedAsSet}
	none := readOfPreset("", "", b).observed("golangci-lint", model.TargetType("config"), o)
	if none.Page != "" || none.Explorer != "" {
		t.Errorf("links %q %q with no base address, want none", none.Page, none.Explorer)
	}
	some := readOfPreset("https://docs.example/rules/", "https://explore.example", b).observed("golangci-lint", model.TargetType("config"), o)
	if some.Page != "https://docs.example/rules/go.errors.1" || some.Explorer != "https://explore.example#/rules/go.errors.1" {
		t.Errorf("links %q %q", some.Page, some.Explorer)
	}
}
