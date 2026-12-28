package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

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
	rule := stepRule(model.Must, model.Trial)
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
	p.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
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
		read, err := entries(context.Background(), model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: key, Severity: model.SeverityError})
		if err != nil || len(read.Entries) != want {
			t.Errorf("%s: %d entries, %v; want %d", key, len(read.Entries), err, want)
		}
	}
	_, err := entries(context.Background(), model.Binding{Tool: "lint-z", Target: model.TargetSource, Key: "known"})
	var refused *model.RuleRefused
	if !errors.As(err, &refused) || !strings.Contains(refused.Msg, "lint-z") {
		t.Errorf("a tool with no plugin: %v", err)
	}
	// an answer that lacks the declared file is refused, and reads no entry
	for _, paths := range [][]string{nil, {"other.conf"}} {
		answered = paths
		_, err := entries(context.Background(), model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: "known", Severity: model.SeverityError})
		if _, ok := errors.AsType[*plugin.AnswerError](err); !ok {
			t.Errorf("an answer of %v: %v", paths, err)
		}
	}
}
