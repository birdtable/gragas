package coreapi_test

import (
	"fmt"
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
// check --list lists the active and trial ones of them as taken, and init
// counts the active ones and pins the tags they are read by. query is held in
// internal/journeys, which reads the book with the real store.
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
			e := explainWorldOfBook(t, func(b *model.Book) {
				scopedBook(b)
				// the name the release's tag gives it in projectInitWorldOf
				b.Identity.Name, book = "fixture-parent", *b
			}, func(map[string]string) {},
				map[string]string{".gragas/pin.json": string(pin), "a/x.go": "package a\n"})

			var want, gated []model.RuleID
			active := 0
			for _, r := range book.Rules {
				if r.Status != model.Retired && project.ScopeFrom(tags).Applies(r).Verdict == project.InScope {
					want = append(want, r.ID)
					if r.Status == model.Active || r.Status == model.Trial {
						gated = append(gated, r.ID)
					}
					if r.Status == model.Active {
						active++
					}
				}
			}
			slices.Sort(want)
			slices.Sort(gated)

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

			listedIs(t, e, gated)
			initHolds(t, e.release, c.parts, c.kinds, active)
		})
	}
}

// listedIs holds check --list of e to taking the rules of gated and no other.
func listedIs(t *testing.T, e *explained, gated []model.RuleID) {
	t.Helper()
	ask := e.ask
	ask.Today, ask.Engine, ask.Releases.Fetch, ask.Plugins.Command = today, "v1.0.0", true, "check"
	checked, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	var listed []model.RuleID
	for _, r := range checked.Listed {
		if r.State != model.StateNotTaken && r.State != model.StateLeftOut {
			listed = append(listed, r.Rule)
		}
	}
	slices.Sort(listed)
	if !slices.Equal(listed, gated) {
		t.Errorf("check --list %v, want %v", listed, gated)
	}
}

// initHolds holds init of a project of parts and kinds over release to
// counting active rules, and to pinning the tags they are read by.
func initHolds(t *testing.T, release map[string]string, parts, kinds []string, active int) {
	t.Helper()
	w, root, f := projectInitWorldOf(t, release, "")
	f.Parts, f.Kinds = parts, kinds
	start := newProjectInit(t, w, root, f, true)
	out, ok := start.Preview(t.Context())
	if !ok {
		t.Fatalf("init: %+v", out.Refusal)
	}
	counted := ""
	for _, s := range out.Plan.Sections {
		if s.Title == "the rules that apply" && len(s.Lines) > 0 {
			counted = s.Lines[0]
		}
	}
	if said := fmt.Sprintf("%d rules apply to the parts followed", active); counted != said {
		t.Errorf("init says %q, want %q", counted, said)
	}
	if out := start.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("init --apply: %+v", out)
	}
	data, ok := w.File(root, pinFile)
	if !ok {
		t.Fatal("init wrote no pin")
	}
	written, err := project.ParsePin(w.Ports().FileNames, pinFile, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(written.Tags, model.DeclaredTags(parts, kinds)) {
		t.Errorf("init pins %v, the rules are read by %v", written.Tags, model.DeclaredTags(parts, kinds))
	}
}
