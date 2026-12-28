package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// notRun is what the host answers a first call of name at version whose module
// did not compile for why.
func notRun(name, version string, why error) error {
	return fmt.Errorf("the plugin %s %s could not be opened: %w: %w", name, version, port.ErrNotCompiled, why)
}

// whyNotRun are the three causes a module does not compile for.
func whyNotRun() map[string]error {
	return map[string]error{
		"a refused module":   fmt.Errorf("%w: it does not compile", port.ErrModule),
		"over its time":      &plugin.LimitError{What: plugin.LimitTime},
		"a refused compiler": errors.New("its module was not compiled, since the system refused the compiler"),
	}
}

// TestARuleBindOverAPluginNotRunIsNotReady: the plugin that serves the tool of
// a binding does not compile at its first call. The bind is not ready, names
// the plugin and its version, keeps the host's error, and says the plugin list
// for a refused module alone. With another version installed it says no older
// one is used, and no older one is asked.
func TestARuleBindOverAPluginNotRunIsNotReady(t *testing.T) {
	t.Parallel()
	for name, why := range whyNotRun() {
		for _, older := range []bool{false, true} {
			w := porttest.NewWorld(t)
			w.SeedSchemas(allSchemas()...)
			rule := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
			var seed porttest.StoreSeed
			seed.HoldBook(rule, format.LoadQueries(), model.Book{Rules: []model.Rule{{ID: "go.style.1", Statement: "Wrap errors.", Strength: model.Must, Status: model.Trial, Origin: model.Authored}}})
			w.SeedStore(seed)
			root := w.Seed("/book", stepBook(rule))
			w.Instant(ruleStoreAt())
			install := func(version string) *porttest.StandinPlugin {
				p := servedBy(w, root, "standin", version, "lint-a")
				p.Facts.Build = standinBuild(false)
				p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
				p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
				return p
			}
			var old *porttest.StandinPlugin
			if older {
				old = install("1.0.0")
			}
			p := install("2.0.0")
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
				return plugin.BuildResponse{}, notRun("standin", "2.0.0", why)
			}
			w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "1.1.0"})
			w.Seed("/examples", map[string]string{"wrong.go": "package a\n", "right.go": "package a // right\n"})
			ports := w.Ports()
			ports.Sandbox = &scriptedSandbox{level: model.Isolated}
			ask := coreapi.ProjectAsk{Plugins: coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox,
				FileJournal: ports.FileJournal, Clock: ports.Clock, Root: root, Command: "bind", Engine: "v0.0.0-test"}}
			record := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
			_, err := coreapi.PlanRuleBind(context.Background(), ports,
				coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: coreapi.BindEntries(ports, ask, root)},
				model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "lint-a", Key: "known"}, Bad: "/examples/wrong.go", Good: "/examples/right.go"})

			if !errors.Is(err, coreapi.ErrNotReady) || !errors.Is(err, why) || !coreapi.IsUnrunPlugin(err) {
				t.Errorf("%s, older %v: %v; want not ready, keeping the host's error", name, older, err)
				continue
			}
			if next, _ := coreapi.PluginNext(err); (next == "gragas plugin list") != errors.Is(why, port.ErrModule) {
				t.Errorf("%s, older %v: next %q", name, older, next)
			}
			if said := err.Error(); !strings.Contains(said, "standin 2.0.0") || strings.Contains(said, "no older version") != older {
				t.Errorf("%s, older %v: said %s", name, older, said)
			}
			if old != nil && len(old.Calls()) != 0 {
				t.Errorf("%s: the older version was asked: %v", name, old.Calls())
			}
		}
	}
}

// TestAProjectCheckRowOfAPluginNotRunHasThePluginCause: a tool's config is read
// by a plugin that does not compile at its first call. The row ends the run not
// ready, has the plugin cause and says whether the module is refused.
func TestAProjectCheckRowOfAPluginNotRunHasThePluginCause(t *testing.T) {
	t.Parallel()
	for name, why := range whyNotRun() {
		w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
		p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
		p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		said := notRun("a-lint", "1.0.0", why)
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{}, said }
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) { return plugin.EntriesResponse{}, said }
		a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "a.json": "{}\n"}).OpenHistory
		got, err := checkIn(t, w, l, a)
		if err != nil || got.Word() != model.NotReady {
			t.Fatalf("%s: %q, %v; want not ready", name, got.Word(), err)
		}
		var row model.NotChecked
		for _, n := range got.NotChecked {
			if n.Cause == model.CausePlugin {
				row = n
			}
		}
		if !strings.Contains(row.Msg, "a-lint 1.0.0") || row.Refused != errors.Is(why, port.ErrModule) {
			t.Errorf("%s: rows %+v", name, got.NotChecked)
		}
	}
}
