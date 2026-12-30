package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// noPlugins is an install with no plugin: nothing is ever opened.
type noPlugins struct{ port.Plugins }

func (noPlugins) List(context.Context, string) ([]model.PluginRef, error) { return nil, nil }

// buildKept is a stand-in that keeps the entries each build is asked for and
// answers the one file it places.
type buildKept struct {
	port.Plugin
	asked *[]plugin.BuildEntry
	// as is the tool the fake stands for, "" for standin.
	as string
}

func (b buildKept) tool() string {
	if b.as == "" {
		return "standin"
	}
	return b.as
}

func (b buildKept) Manifest() plugin.Tool {
	return plugin.Tool{Tool: b.tool(), ToolVersions: ">=1.0.0", Place: []string{b.tool() + ".json"}, Targets: []plugin.Target{plugin.TargetSource},
		Provides: []plugin.Op{plugin.OpBuild}, Build: &plugin.ManifestBuild{Names: []string{b.tool() + ".json"}}}
}

func (b buildKept) Build(_ context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	for _, p := range req.Packages {
		*b.asked = append(*b.asked, p.Entries...)
	}
	return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: b.tool() + ".json", Text: "{}\n", Role: plugin.RoleBuilt}}}, nil
}

// TestInitAndCheckFillWithTheBindingTheChainHolds. Risk: a project that names a
// place is given the severity or the value of a binding the release left out.
func TestInitAndCheckFillWithTheBindingTheChainHolds(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, severity model.Severity, value string, tightens model.RuleID) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k",
			Severity: severity, Value: value, Tightens: tightens,
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}}}
	}
	winner := rule("go.b.1", model.SeverityError, "high", "")
	winner.Relations = &model.Relations{Conflicts: []model.RuleID{"go.a.1"}}
	decided := []model.Decision{{Slug: "d", Cites: &model.Cites{Bindings: []string{"go.b.1 standin k"}}}}
	tightened := []model.Rule{rule("go.a.1", model.SeverityWarning, "high", ""), rule("go.b.1", model.SeverityError, "high", "go.a.1")}
	resolved := []model.Rule{rule("go.a.1", model.SeverityWarning, "low", ""), winner}
	for name, rules := range map[string][]model.Rule{
		"tightened, the parent first": tightened,
		"tightened, the child first":  {tightened[1], tightened[0]},
		"resolved, the loser first":   resolved,
		"resolved, the winner first":  {resolved[1], resolved[0]},
	} {
		book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}}, Rules: rules, Decisions: decided}
		pinned := map[string]any{"views": []any{"web/**"}}
		own := ownSettings{plugins: noPlugins{}}

		filled, err := completedEntries(context.Background(), own.plugins, own.at, book, pinned, plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}})
		if err != nil || len(filled) != 1 {
			t.Fatalf("%s: init fills %+v, %v; want one entry", name, filled, err)
		}
		if got := filled[0].Binding; got.Severity != model.SeverityError || got.Value != "high" {
			t.Errorf("%s: init writes %s %v; want error high", name, got.Severity, got.Value)
		}

		f, err := newPlaceFill(book, pinned)
		if err != nil {
			t.Fatal(err)
		}
		if _, f.chain, err = presetChain(context.Background(), port.Ports{Plugins: own.plugins}, own.at, book); err != nil {
			t.Fatal(err)
		}
		var asked []plugin.BuildEntry
		unlisted := map[string]string{}
		f.complete(context.Background(), nil, release.Fetched{}, buildKept{asked: &asked},
			[]audit.Binding{{Rule: "go.a.1", Tool: "standin", Key: "k"}, {Rule: "go.b.1", Tool: "standin", Key: "k"}},
			releaseSide{map[string][]byte{"standin.json": []byte("{}\n")}, unlisted, nil})
		if len(asked) != 1 || len(unlisted) != 0 {
			t.Fatalf("%s: check asks for %+v, leaves %v; want one entry", name, asked, unlisted)
		}
		if asked[0].Severity == nil || *asked[0].Severity != plugin.SeverityError || asked[0].Value != canon.String("high") {
			t.Errorf("%s: check writes %+v; want error high", name, asked[0])
		}
	}
}
