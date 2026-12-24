package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// noPlugins is an install with no plugin: nothing is ever opened.
type noPlugins struct{ port.Plugins }

func (noPlugins) List(context.Context, string) ([]model.PluginRef, error) { return nil, nil }

// mergeKept is a stand-in that keeps the entries each merge is asked for and
// answers the one file it places.
type mergeKept struct {
	port.Plugin
	asked *[]plugin.PresetEntry
}

func (mergeKept) Manifest() plugin.Tool {
	return plugin.Tool{Tool: "standin", ToolVersions: ">=1.0.0", Place: []string{"standin.json"},
		Merge: &plugin.Merge{Project: "project.json", File: "standin.json"}}
}

func (m mergeKept) Merge(_ context.Context, req plugin.MergeRequest) (plugin.MergeResponse, error) {
	*m.asked = append(*m.asked, req.Entries...)
	return plugin.MergeResponse{Merged: true, Files: []plugin.MergedFile{{Path: "standin.json", Text: "{}\n"}}}, nil
}

// TestInitAndCheckFillWithTheBindingTheChainHolds. Risk: a project that names a
// place is given the severity or the value of a binding the release left out.
func TestInitAndCheckFillWithTheBindingTheChainHolds(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, severity model.Severity, value string, tightens model.RuleID) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Bindings: []model.Binding{{Tool: "standin", Key: "k",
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

		filled, err := own.filledEntries(context.Background(), toPlace{files: []project.PlaceFile{{Tool: "standin"}}}, book, pinned)
		if err != nil || len(filled) != 1 || len(filled[0].entries) != 1 {
			t.Fatalf("%s: init fills %+v, %v; want one entry", name, filled, err)
		}
		if got := filled[0].entries[0].Binding; got.Severity != model.SeverityError || got.Value != "high" {
			t.Errorf("%s: init writes %s %v; want error high", name, got.Severity, got.Value)
		}

		f, err := newPlaceFill(book, pinned)
		if err != nil {
			t.Fatal(err)
		}
		if f.chain, err = presetChain(context.Background(), port.Ports{Plugins: own.plugins}, own.at, book); err != nil {
			t.Fatal(err)
		}
		var asked []plugin.PresetEntry
		unlisted := map[string]string{}
		f.complete(context.Background(), mergeKept{asked: &asked},
			[]audit.Binding{{Rule: "go.a.1", Tool: "standin", Key: "k"}, {Rule: "go.b.1", Tool: "standin", Key: "k"}},
			map[string][]byte{"standin.json": []byte("{}\n")}, unlisted)
		if len(asked) != 1 || len(unlisted) != 0 {
			t.Fatalf("%s: check asks for %+v, leaves %v; want one entry", name, asked, unlisted)
		}
		if asked[0].Severity == nil || *asked[0].Severity != plugin.SeverityError || asked[0].Value != canon.String("high") {
			t.Errorf("%s: check writes %+v; want error high", name, asked[0])
		}
	}
}
