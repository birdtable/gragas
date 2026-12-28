package coreapi_test

import (
	"path"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// scopedBook puts a kind scope and a kind exemption on two go rules.
func scopedBook(b *model.Book) {
	for i := range b.Rules {
		switch b.Rules[i].ID {
		case "go.errors.1":
			b.Rules[i].Scope = &model.RuleScope{Kinds: []string{"service"}}
		case "go.layout.1":
			b.Rules[i].Exemptions = []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main package."}}
		}
	}
}

// TestSixProjectsAreAnsweredTheSameRules: status and explain name the rules
// the one answer puts in scope, in six projects, one of them with no kind.
// Planted failure: a command that decides it its own way.
func TestSixProjectsAreAnsweredTheSameRules(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		parts, kinds []string
	}{
		{"a service", []string{"go"}, []string{"service"}},
		{"a library", []string{"go"}, []string{"library"}},
		{"no kind", []string{"go"}, nil},
		{"two kinds", []string{"go"}, []string{"library", "service"}},
		{"a web page", []string{"web"}, []string{"service"}},
		{"two parts", []string{"go", "web"}, []string{"library"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tags := model.DeclaredTags(c.parts, c.kinds)
			pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: tags, Format: 1})
			if err != nil {
				t.Fatal(err)
			}
			var book model.Book
			e := explainWorldOfBook(t, func(b *model.Book) { scopedBook(b); book = *b }, func(map[string]string) {},
				map[string]string{".gragas/pin.json": string(pin), "a/x.go": "package a\n"})

			var want []model.RuleID
			for _, r := range book.Rules {
				if r.Status != model.Retired && project.ScopeFrom(tags).Applies(r).Verdict == project.InScope {
					want = append(want, r.ID)
				}
			}
			slices.Sort(want)

			// explain of a rule fetches the release the other two commands read
			if _, err := e.explain(t, "", untooled); err != nil {
				t.Fatal(err)
			}
			explained, err := e.explain(t, "", ".")
			if err != nil {
				t.Fatal(err)
			}
			var told []model.RuleID
			for _, r := range explained.Rules {
				told = append(told, r.Rule)
			}
			slices.Sort(told)
			status, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
				coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema})
			if err != nil {
				t.Fatal(err)
			}
			var stated []model.RuleID
			for _, g := range status.Groups {
				for _, r := range g.Rules {
					stated = append(stated, r.ID)
				}
			}
			slices.Sort(stated)
			if len(want) == 0 || !slices.Equal(stated, want) || !slices.Equal(told, want) {
				t.Errorf("in scope %v\nstatus %v\nexplain %v", want, stated, told)
			}
		})
	}
}
