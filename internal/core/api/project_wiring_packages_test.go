package coreapi

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAToolInForceInOnePackageIsWiredForTheProject: the pin declares both
// kinds, so its own scope is exempt, and the one package of the other kind
// brings the rule's tool into init's tools and into the hooks check reads.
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
