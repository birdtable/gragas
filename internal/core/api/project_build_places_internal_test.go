package coreapi

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestARuleThatSharesAKeyWithOneThatWaitsReachesTheBuild. Risk: two rules bind
// one key, one fills from a place the project has not named, and the other is
// left out of the placed file with it, or given to the plugin twice.
func TestARuleThatSharesAKeyWithOneThatWaitsReachesTheBuild(t *testing.T) {
	t.Parallel()
	bound := func(options map[string]any, fills any) []model.Binding {
		return []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k", Severity: model.SeverityError, Options: options, Fills: fills}}
	}
	plain := bound(map[string]any{"rules": map[string]any{"x": "error"}}, nil)
	waits := bound(map[string]any{"rules": map[string]any{"y": []any{nil}}}, map[string]any{"/rules/y/0": "views"})
	var at model.Root
	for name, order := range map[string][2]model.RuleID{
		"the rule with no place first": {"go.a.1", "go.b.1"},
		"the rule with a place first":  {"go.b.1", "go.a.1"},
	} {
		with, without := order[1], order[0]
		other := bound(map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "other"})
		other[0].Key = "c"
		book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}, {ID: "other", Shape: "paths"}}}, Rules: []model.Rule{
			{ID: without, Status: model.Active, Bindings: plain}, {ID: with, Status: model.Active, Bindings: waits},
			{ID: "go.c.1", Status: model.Active, Bindings: other},
		}}
		bs := []audit.Binding{{Rule: "go.a.1", Tool: "standin", Key: "k"}, {Rule: "go.b.1", Tool: "standin", Key: "k"}, {Rule: "go.c.1", Tool: "standin", Key: "c"}}
		for _, named := range []bool{false, true} {
			pinned, want, deny := map[string]any{"other": []any{"api/**"}}, []model.RuleID{without}, "map[x:error]"
			if named {
				pinned["views"], want = []any{"web/**"}, []model.RuleID{"go.a.1", "go.b.1"}
				deny = "map[x:error y:[web/**]]"
			}
			built, err := completedEntries(context.Background(), noPlugins{}, at, book, pinned, plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range built {
				opt := e.Binding.Options["rules"]
				if e.Binding.Key == "c" {
					opt = e.Binding.Options["deny"]
				}
				got = append(got, fmt.Sprint(e.Binding.Key, e.Rules, opt))
			}
			slices.Sort(got)
			both := []string{"c[go.c.1] [api/**]", fmt.Sprint("k", want, " ", deny)}
			if !slices.Equal(got, both) {
				t.Errorf("%s, named %v: the build is given %v; want %v", name, named, got, both)
			}

			f, err := newPlaceFill(book, pinned)
			if err != nil {
				t.Fatal(err)
			}
			if f.chain, err = presetChain(context.Background(), port.Ports{Plugins: noPlugins{}}, at, book); err != nil {
				t.Fatal(err)
			}
			var asked []plugin.BuildEntry
			unlisted := map[string]string{}
			f.complete(context.Background(), nil, release.Fetched{}, buildKept{asked: &asked}, bs,
				releaseSide{map[string][]byte{"standin.json": []byte("{}\n")}, unlisted})
			got = nil
			for _, e := range asked {
				got = append(got, fmt.Sprint(e.Key, e.Rules))
			}
			slices.Sort(got)
			rebuilt := []string{"c[go.c.1]", fmt.Sprint("k", want)}
			if !slices.Equal(got, rebuilt) || len(unlisted) != 0 {
				t.Errorf("%s, named %v: check asks for %v, leaves %v; want %v", name, named, got, unlisted, rebuilt)
			}
		}
	}
}
