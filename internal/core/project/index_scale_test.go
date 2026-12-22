package project_test

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The scale an explain index is held at: a book of ten thousand rules over a
// repository of three hundred packages.
const (
	scaleRules     = 10_000
	scaleManifests = 300
)

// scaleWorld is a project of scaleManifests packages, each with its manifest
// (the fixture's two and the rest made here),
// and a book of scaleRules rules, each bound to a tool entry and scoped to
// paths.
func scaleWorld(t testing.TB) (*cacheWorld, model.Book) {
	t.Helper()
	c := newCacheWorld(t)
	for i := range scaleManifests - 2 { // the fixture holds two
		c.files[fmt.Sprintf("pkg/p%03d/.gragas/manifest.json", i)] = fmt.Sprintf("parts: [go]\nname: p%03d\n", i)
	}
	c.w.Seed(repoDir, c.files)
	book := model.Book{Rules: make([]model.Rule, 0, scaleRules)}
	for i := range scaleRules {
		book.Rules = append(book.Rules, model.Rule{
			ID: model.RuleID(fmt.Sprintf("go.scale.%d", i+1)), Aliases: []model.RuleID{model.RuleID(fmt.Sprintf("S%d", i))},
			Statement: fmt.Sprintf("Hold entry %d of the scale book in every package it scopes.", i), Status: "active",
			Scope:    &model.RuleScope{Paths: []string{fmt.Sprintf("pkg/p%03d/**", i%scaleManifests)}},
			Bindings: []model.Binding{{Tool: "golangci-lint", Key: fmt.Sprintf("linters.settings.k%d", i)}},
		})
	}
	return c, book
}

// scalePreset is the resolved chain of the scale book: each rule's one entry
// as its own layer set it, so the index carries the preset a warm explain
// observes against, at the size the budget row holds.
func scalePreset(book model.Book) model.Resolved {
	r := model.Resolved{Layers: []string{"scale"}, Entries: make([]model.ResolvedEntry, 0, len(book.Rules))}
	for _, rule := range book.Rules {
		for _, b := range rule.Bindings {
			b.Target, b.Severity, b.Value = "config", "error", true
			r.Entries = append(r.Entries, model.ResolvedEntry{Rule: rule.ID, Binding: b, Layer: "scale", How: model.ResolvedSet, Decision: "scale-decision"})
		}
	}
	return r
}

// coldBuild is the build of the scale index: the manifests by one listing,
// then the book's rows.
func (c *cacheWorld) coldBuild(book model.Book, n *int) func() (project.Index, error) {
	return func() (project.Index, error) {
		*n++
		ms, err := project.Manifests(c.tree, c.w.Ports().FileNames, c.l, ".gragas/manifest.json")
		if err != nil {
			return project.Index{}, err
		}
		return project.IndexOf(book, ms, scalePreset(book)), nil
	}
}

// TestAWarmIndexAtScaleReadsEachKeyFileOnce: at ten thousand rules and three
// hundred manifests, a warm explain reads the lock and each manifest once,
// lists nothing and builds nothing, and answers every row the cold one built.
// The cost of a warm load is held by count here; its time is the benchmark's
// below.
func TestAWarmIndexAtScaleReadsEachKeyFileOnce(t *testing.T) {
	t.Parallel()
	c, book := scaleWorld(t)
	builds := 0
	cold, warm, err := c.cache("1.0.0").Explain(c.l, ".gragas/lock.json", c.book(t), c.coldBuild(book, &builds))
	if err != nil || warm || builds != 1 || len(cold.Rows) != scaleRules || len(cold.Manifests) != scaleManifests {
		t.Fatalf("cold: %d rows, %d manifests, warm %v, builds %d, %v", len(cold.Rows), len(cold.Manifests), warm, builds, err)
	}
	c.tree.read = nil
	got, warm, err := c.cache("1.0.0").Explain(c.l, ".gragas/lock.json", c.book(t), c.coldBuild(book, &builds))
	if err != nil || !warm || builds != 1 {
		t.Fatalf("warm: warm %v, builds %d, %v", warm, builds, err)
	}
	if len(c.tree.read) != 1+scaleManifests {
		t.Errorf("a warm load read %d files, want the lock and %d manifests", len(c.tree.read), scaleManifests)
	}
	seen := map[string]bool{}
	for _, p := range c.tree.read {
		if seen[p] {
			t.Errorf("a warm load read %s twice", p)
		}
		seen[p] = true
	}
	if len(got.Rows) != scaleRules || got.Rows[scaleRules-1].ID != cold.Rows[scaleRules-1].ID {
		t.Errorf("the warm index has %d rows, want the cold one's %d", len(got.Rows), scaleRules)
	}
	t.Logf("the scale index file is %d bytes", len(c.store.files[c.explainFile()]))
}

// BenchmarkWarmExplainIndexAtScale is the time of one warm load of the scale
// index: the owned read of the file, its digest, its decode, and the lock and
// manifests read and summed.
func BenchmarkWarmExplainIndexAtScale(b *testing.B) {
	c, book := scaleWorld(b)
	builds := 0
	if _, _, err := c.cache("1.0.0").Explain(c.l, ".gragas/lock.json", c.book(b), c.coldBuild(book, &builds)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		c.tree.read = c.tree.read[:0]
		if _, warm, err := c.cache("1.0.0").Explain(c.l, ".gragas/lock.json", c.book(b), c.coldBuild(book, &builds)); err != nil || !warm {
			b.Fatalf("warm %v, %v", warm, err)
		}
	}
}
