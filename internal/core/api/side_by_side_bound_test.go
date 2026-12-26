package coreapi

import (
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoMoreThanFourJobsRunAtOnce: the bound is what holds the memory of the
// plugins' calls, whatever the number of jobs.
func TestNoMoreThanFourJobsRunAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var running atomic.Int32
		release, done := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			sideBySide(12, func(int) {
				running.Add(1)
				<-release
			})
		}()
		synctest.Wait()
		got := running.Load()
		close(release)
		<-done
		if want := min(mostAtOnce, runtime.GOMAXPROCS(0)); int(got) != want || running.Load() != 12 {
			t.Errorf("%d ran at once and %d in all, want %d and 12", got, running.Load(), want)
		}
	})
}

// standins installs a stand-in for each of facts.
func standins(facts ...plugin.Tool) (*porttest.Standin, []*porttest.StandinPlugin) {
	host := &porttest.Standin{}
	var all []*porttest.StandinPlugin
	for _, f := range facts {
		f.Build, f.Provides = &plugin.ManifestBuild{}, []plugin.Op{plugin.OpBuild}
		p := &porttest.StandinPlugin{Facts: f}
		host.Install("/book", model.PluginRef{Name: f.Name, Version: f.Version}, p)
		all = append(all, p)
	}
	return host, all
}

// TestAClashClosesThePluginOpenedAfterIt: the plugins are all open before the
// clash is found, so the one past it is closed too.
func TestAClashClosesThePluginOpenedAfterIt(t *testing.T) {
	t.Parallel()
	served := func(name, tool string) plugin.Tool {
		return plugin.Tool{Name: name, Version: "1.0.0", Tool: tool, ToolVersions: ">=1.0.0"}
	}
	host, all := standins(served("first", "lint"), served("second", "lint"), served("third", "vet"))
	tested := &model.Tested{Tools: []model.Version{{Name: "lint", Version: "1.5.0"}}}
	_, _, err := choosePlugins(t.Context(), host, "/book", tested)
	if err == nil || !strings.Contains(err.Error(), "both serve") {
		t.Fatalf("choosePlugins = %v, want the clash", err)
	}
	for i, p := range all {
		if opened, closed := p.Opened(); opened != 1 || closed != 1 {
			t.Errorf("plugin %d was opened %d times and closed %d", i, opened, closed)
		}
	}
}

// TestAFailedPresetIsStatedBeforeALaterRequestThatCannotBeMade: the first
// failure in the tools' order is the one said.
func TestAFailedPresetIsStatedBeforeALaterRequestThatCannotBeMade(t *testing.T) {
	t.Parallel()
	host, all := standins(
		plugin.Tool{Name: "alpha", Version: "1.0.0", Tool: "alpha", ToolVersions: ">=1.0.0", Targets: []plugin.Target{"rule"}},
		plugin.Tool{Name: "beta", Version: "1.0.0", Tool: "beta", ToolVersions: "<2.0.0", Targets: []plugin.Target{"rule"}},
	)
	broke := errors.New("alpha broke")
	all[0].OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return plugin.BuildResponse{}, broke }
	served, _, err := choosePlugins(t.Context(), host, "/book", nil)
	if err != nil {
		t.Fatal(err)
	}
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{
		{Tool: "alpha", Key: "k", Target: "rule"}, {Tool: "beta", Key: "k", Target: "rule"},
	}}}}
	_, _, err = pluginPresetFiles(t.Context(), port.Ports{}, "/book", book, model.Chain{}, served)
	if err == nil || !strings.Contains(err.Error(), "alpha could not write its preset") {
		t.Errorf("pluginPresetFiles = %v, want alpha's failure", err)
	}
}
