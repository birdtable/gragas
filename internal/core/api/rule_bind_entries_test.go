package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestABindsEntriesAreWhatTheToolReadsFromThePresetOfThatBinding: the plugin
// writes the preset of the one binding and is asked what the tool reads in it,
// so a key the tool does not have is not among the entries. A tool with no
// installed plugin is refused by name.
func TestABindsEntriesAreWhatTheToolReadsFromThePresetOfThatBinding(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	// the store answers the book's rows to the load that holds its rule file
	// with no pair, so a bind may give it one
	rule := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	var seed porttest.StoreSeed
	seed.HoldBook(rule, format.LoadQueries(), model.Book{Rules: []model.Rule{{ID: "go.style.1", Statement: "Wrap errors.", Strength: model.Must, Status: model.Trial, Origin: model.Authored}}})
	w.SeedStore(seed)
	// the plugin's call takes an absolute root
	root := w.Seed("/book", stepBook(rule))
	w.Instant(ruleStoreAt())
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Build = standinBuild(false)
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	answered := []string{"standin.conf"}
	var built []any // the value of each entry the plugin was asked to write
	p.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
		built = append(built, r.Packages[0].Entries[0].Value)
		out := plugin.BuildResponse{}
		for _, path := range answered {
			out.Files = append(out.Files, plugin.BuiltFile{Path: path, Role: plugin.RoleBuilt, Text: r.Packages[0].Entries[0].Key + "\n"})
		}
		return out, nil
	}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		out := plugin.EntriesResponse{}
		if key := strings.TrimSpace(*in.Config[0].Data.Text); key == "known" {
			out.Entries = []plugin.Entry{{Key: key, On: true}}
		}
		return out, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "1.1.0"})
	w.SeedStep("lint-a", plugin.Result{Kind: plugin.KindRun})
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	ask := coreapi.ProjectAsk{Plugins: coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox,
		FileJournal: ports.FileJournal, Clock: ports.Clock, Root: root, Command: "bind", Engine: "v0.0.0-test"}}
	entries := coreapi.BindEntries(ports, ask, root)

	for key, want := range map[string]int{"known": 1, "unknown": 0} {
		got, _, err := entries(context.Background(), model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: key, Severity: model.SeverityError}, false)
		if err != nil || len(got) != want {
			t.Errorf("%s: %d entries, %v; want %d", key, len(got), err, want)
		}
	}
	_, _, err := entries(context.Background(), model.Binding{Tool: "lint-z", Target: model.TargetSource, Key: "known"}, false)
	var refused *model.RuleRefused
	if !errors.As(err, &refused) || !strings.Contains(refused.Msg, "lint-z") {
		t.Errorf("a tool with no plugin: %v", err)
	}
	// a tool that keeps each rule in a file of its own is refused a binding
	// with no body before its plugin writes, and is given the body it has
	p.Facts.Config = &plugin.ToolConfig{RuleFiles: &plugin.ConfigRules{}}
	built = nil
	bare := model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: "known", Severity: model.SeverityError}
	if _, _, err := entries(context.Background(), bare, false); !errors.As(err, &refused) || len(built) != 0 {
		t.Errorf("no body: %v, %d builds", err, len(built))
	}
	bare.Value = "a body"
	if _, _, err := entries(context.Background(), bare, false); err != nil || len(built) != 1 || built[0] != canon.String("a body") {
		t.Errorf("a body: %v, built %v", err, built)
	}
	p.Facts.Config = nil
	// a bind given two folders is refused with no plan where the plugin takes
	// no pair of several files, and planned where it does
	w.Seed("/examples", map[string]string{"wrong/a.go": "package a\n", "right/a.go": "package a // right\n"})
	record := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	folders := model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "lint-a", Key: "known"}, Bad: "/examples/wrong", Good: "/examples/right"}
	for _, takes := range []bool{false, true} {
		p.Facts.PairTrees, built = &takes, nil
		plan, err := coreapi.PlanRuleBind(context.Background(), ports, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: entries}, folders)
		switch {
		case takes && (err != nil || plan == nil):
			t.Errorf("folders the tool takes: %v", err)
		case !takes && (!errors.As(err, &refused) || plan != nil || len(built) != 0 || !strings.Contains(refused.Msg, "lint-a takes no pair of several files")):
			t.Errorf("folders the tool takes none of: %v, %d builds", err, len(built))
		}
	}
	p.Facts.PairTrees = nil
	// an answer that lacks the declared file is refused, and reads no entry
	for _, paths := range [][]string{nil, {"other.conf"}} {
		answered = paths
		_, _, err := entries(context.Background(), model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: "known", Severity: model.SeverityError}, false)
		if _, ok := errors.AsType[*plugin.AnswerError](err); !ok {
			t.Errorf("an answer of %v: %v", paths, err)
		}
	}
}
