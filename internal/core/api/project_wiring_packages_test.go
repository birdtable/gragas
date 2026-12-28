package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAToolInForceInOnePackageIsWiredForTheProject: the pin declares both
// kinds, so its own scope is exempt, and the one package of the other kind
// brings the rule's tool into init's tools and into init's hooks.
// Planted failure: the packages' scopes are the declared scope alone.
func TestAToolInForceInOnePackageIsWiredForTheProject(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Status: model.Active,
		Scope:      &model.RuleScope{Parts: []string{"go"}},
		Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main package."}},
		Bindings:   []model.Binding{{Tool: "only", Severity: model.SeverityError, RunPoint: model.RunCommit}},
	}}}
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{
		"lib/.gragas/manifest.json": `{"format":1,"kinds":["library"],"parts":["go"]}` + "\n",
		"cmd/.gragas/manifest.json": `{"format":1,"kinds":["tool"],"parts":["go"]}` + "\n",
	})
	tags := model.DeclaredTags([]string{"go"}, []string{"library", "tool"})
	f := ProjectInit{}
	f.Files.Manifest = ".gragas/manifest.json"
	f = f.overPackages(context.Background(), w.Ports(), root)
	scopes := f.scopes(book, tags)
	if got := usedTools(book, scopes); !slices.Equal(got, []string{"only"}) {
		t.Errorf("tools = %v, want only", got)
	}
	if got := hookTiers(book, scopes); got["only"] != model.TierPreCommit {
		t.Errorf("hooks = %v, want only at pre-commit", got)
	}
}

// TestInitSaysItCountedThePinsScopeAlone: a package's manifest that cannot be
// read leaves the pin's own scope, and init's plan says so; a readable one
// gets no such line. Planted failure: the line is not said.
func TestInitSaysItCountedThePinsScopeAlone(t *testing.T) {
	t.Parallel()
	for name, manifest := range map[string]string{"not read": "{\n", "read": `{"format":1,"parts":["go"]}` + "\n"} {
		w := porttest.NewWorld(t)
		root := w.Seed("proj", map[string]string{"lib/.gragas/manifest.json": manifest})
		f := ProjectInit{Parts: []string{"go"}}
		f.Files.Manifest = ".gragas/manifest.json"
		f = f.overPackages(context.Background(), w.Ports(), root)
		lines := summarySection(f, model.Book{}, nil).Lines
		if said := slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "pin's own scope alone") }); said != (name == "not read") {
			t.Errorf("%s: lines = %q", name, lines)
		}
	}
}

// TestInitSaysToEditThePinThatStays: where no kind is named and a rule
// depends on one, the plan says to name them by --kinds, and over a pin init
// keeps or on a move of the parts, where --kinds is refused, in the pin.
// Planted failure: --kinds is advised over every pin.
func TestInitSaysToEditThePinThatStays(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Status: model.Active, Scope: &model.RuleScope{Kinds: []string{"library"}}}}}
	pin := model.Pin{Tags: []string{"part:go"}}
	for name, c := range map[string]struct {
		form ProjectInit
		want string
	}{
		"a new pin":  {ProjectInit{Parts: []string{"go"}}, "with --kinds"},
		"a kept pin": {ProjectInit{Parts: []string{"go"}, kept: true, keeps: pin}, "in the tags of .gragas/pin.json"},
		"a move":     {ProjectInit{Parts: []string{"go"}, moved: &pin}, "in the tags of .gragas/pin.json"},
	} {
		lines := summarySection(c.form, book, nil).Lines
		if last := lines[len(lines)-1]; !strings.Contains(last, "no kind is named and 1 rule depends on one") || !strings.Contains(last, c.want) {
			t.Errorf("%s: line = %q, want it %s", name, last, c.want)
		}
	}
}
