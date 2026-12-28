package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// monorepoWorld is an explainWorld of two packages, each folder with its own
// config of golangci-lint: its plugin reads errorlint on from the root's
// file and nothing from a package's.
func monorepoWorld(t *testing.T) *explained {
	t.Helper()
	const tool, config = "golangci-lint", ".golangci.yml"
	e := explainWorld(t, map[string]string{
		config: "root\n", "packages/app/" + config: "app\n",
		"packages/app/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nname: app\n"),
		"packages/app/main.go":               "package main\n",
		"packages/lib/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nname: lib\n"),
	})
	// a rule asked fetches the release, which an entry and a path read of the cache
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.5.0"})
	e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	p := servedBy(e.World, e.root, "g-lint", "1.0.0", tool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if *req.Config[0].Data.Text == "app\n" {
			return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
		}
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errorlint", On: true, Value: canon.Bool(true)}}}, nil
	}
	ports := e.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a := &e.ask.Plugins
	a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, ports.Sandbox, ports.FileJournal, ports.Clock
	e.ask.Readers.Rows = append(e.ask.Readers.Rows, coreapi.Reader{Tool: tool, Files: []string{config}, Kind: "entries"})
	return e
}

// TestExplainAnswersForThePackageAskedAndNamesWhereAnEntryStandsOtherwise: the
// entry is read in the package of the working folder, and of the path asked, by
// that package's config, and each package where it stands otherwise is named.
//
// Risk: explain reads the root's config in a package, and says the opposite of
// what check finds there.
func TestExplainAnswersForThePackageAskedAndNamesWhereAnEntryStandsOtherwise(t *testing.T) {
	t.Parallel()
	const inApp, atRoot = "absent in packages/app (packages/app/.golangci.yml)", "at the root (.golangci.yml)"
	entry := []string{"golangci-lint", "errorlint"}
	for name, c := range map[string]struct {
		here            string
		asked           []string
		unit, elsewhere string
		absent          bool
	}{
		"the root":            {asked: entry, unit: "the root", elsewhere: inApp},
		"a package's folder":  {here: "packages/app", asked: entry, unit: "packages/app", elsewhere: atRoot, absent: true},
		"a package with none": {here: "packages/lib", asked: entry, unit: "packages/lib", elsewhere: inApp},
		"a file of a package": {asked: []string{"packages/app/main.go"}, unit: "packages/app", elsewhere: atRoot, absent: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := monorepoWorld(t).explain(t, c.here, c.asked...)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(got.Observations, func(o model.ObservedEntry) bool { return o.Key == "errorlint" })
			if i < 0 || got.Unit != c.unit {
				t.Fatalf("unit %q, observations %+v, not read %+v; want errorlint in %q", got.Unit, got.Observations, got.NotRead, c.unit)
			}
			o := got.Observations[i]
			if said := strings.Join(o.Elsewhere, "; "); !strings.Contains(said, c.elsewhere) || (o.Word == model.ObservedAbsent) != c.absent {
				t.Errorf("word %q, elsewhere %q; want absent %v and %q", o.Word, said, c.absent, c.elsewhere)
			}
		})
	}
}
