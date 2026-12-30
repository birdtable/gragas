package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAGonePlacedFileOfAToolWithNoConfigBlockIsOneFinding: two rules are held
// by a tool that is run with the file the release places, whose plugin names no
// config of the tool's own.
func TestAGonePlacedFileOfAToolWithNoConfigBlockIsOneFinding(t *testing.T) {
	t.Parallel()
	doc := twoStandinRules(t)
	const rules = ", so 2 rules are not held: go.errors.1 (a), go.errors.2 (b) | "
	const first = `{"rule": "go.errors.1", "reason": "r"}`
	for name, c := range map[string]struct {
		bare        bool
		skips       string
		said, holds string // holds is "" where the row ends on no rules
	}{
		"held by the lock":   {said: "is gone, and the lock holds ", holds: rules},
		"never placed":       {bare: true, said: " is not there", holds: rules},
		"one rule skipped":   {skips: first, said: "is gone", holds: ", so 1 rule is not held: go.errors.2 (b) | "},
		"every rule skipped": {skips: first + `,{"rule": "go.errors.2", "reason": "r"}`, said: "is gone"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := (placedProject{
				gone: true, held: presetKeys, bare: c.bare, skips: c.skips,
				bundle:  func(string) string { return bookText(t, doc) },
				install: readsPlaced,
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := placedSaid(got)
			if strings.Contains(said, "\n") || !strings.Contains(said, c.said) || !strings.Contains(said, c.holds) ||
				strings.Contains(said, "not held") != (c.holds != "") ||
				!strings.HasSuffix(said, " | type gragas preset to place it again") {
				t.Errorf("check says of the placed file:\n%s\nwant one finding that holds %q, %q and the line that places it", said, c.said, c.holds)
			}
		})
	}
}

// TestASkippedRuleIsNotInTheFindingOfAMissingConfig: the tool looks for a
// config of its own, which is not there, and the first of its two rules is
// skipped for the whole project.
func TestASkippedRuleIsNotInTheFindingOfAMissingConfig(t *testing.T) {
	t.Parallel()
	doc := twoStandinRules(t)
	got, _, err := (placedProject{
		held: presetKeys, manifest: ownConfig(), skips: `{"rule": "go.errors.1", "reason": "r"}`,
		bundle: func(string) string { return bookText(t, doc) },
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, Beside: []string{}}
			return p
		},
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := placedSaid(got)
	if !strings.Contains(said, "tool-config standin.yml: ") || !strings.Contains(said, ", so 1 rule is not held: go.errors.2 (b)") || strings.Contains(said, "go.errors.1") {
		t.Errorf("check says of the missing config:\n%s\nwant one finding that names go.errors.2 alone", said)
	}
}

// twoStandinRules is the release's rulebook with go.errors.1 and go.errors.2
// alone bound, both by standin.
func twoStandinRules(t *testing.T) model.Book {
	t.Helper()
	doc := releasedBook(t)
	doc.Identity.Name, doc.Identity.Version = "example", "1.0.0"
	doc.Identity.Extends, doc.Exclusions = nil, nil
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
	second := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.2" })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Key, b.Target, b.Rung, b.Value, b.Options = "standin", "a", "source", 0, true, nil
	for i := range doc.Rules {
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	doc.Rules[at].Bindings = []model.Binding{b}
	b.Key = "b"
	doc.Rules[second].Bindings, doc.Rules[second].Status = []model.Binding{b}, doc.Rules[at].Status
	return doc
}
