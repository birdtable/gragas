package coreapi_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// stateRecordWorld is a project whose book binds the tool lint-a, tested at 2.5.0,
// with the state file state in its tree, and the plugin that reads lint-a's
// config at that version: a check of it finds lint-a at 2.5.0. It answers the
// loaded project and the ask that opens the history with files as git's index.
func stateRecordWorld(t *testing.T, state string, index map[string]string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	return toolsRecordWorld(t, state, index, "lint-a")
}

// toolsRecordWorld is stateRecordWorld over each of tools, one rule, one
// tested row, one reader and one plugin each.
func toolsRecordWorld(t *testing.T, state string, index map[string]string, tools ...string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	return ruledRecordWorld(t, state, index, func(*model.Rule) {}, tools...)
}

// ruledRecordWorld is toolsRecordWorld with edit made to each of its rules.
func ruledRecordWorld(t *testing.T, state string, index map[string]string, edit func(*model.Rule), tools ...string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	w := tableWorld(t)
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
	identity, rules := testedIdentity("0.1.0"), []model.Rule{}
	identity.Tested.Tools = nil
	for i, tool := range tools {
		identity.Tested.Tools = append(identity.Tested.Tools, model.Version{Name: tool, Version: "2.5.0"})
		rules = append(rules, changed(rule(fmt.Sprintf("go.errors.%d", i+1), "active", tool, "k"), edit))
	}
	book := w.Seed("/book", projBook(goRules(rules...), func(b *model.Book) { b.Identity = identity }))
	files := map[string]string{"a.json": "{}\n"}
	if state != "" {
		files[stateFile] = state
	}
	root := w.Seed("/proj", files)
	var readers []coreapi.Reader
	for _, tool := range tools {
		w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.5.0"})
		w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
		p := servedBy(w, root, strings.TrimPrefix(tool, "lint-")+"-lint", "1.0.0", tool)
		p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
		}
		readers = append(readers, coreapi.Reader{Tool: tool, Files: []string{"a.json"}, Kind: "entries"})
	}
	pw := projWorld{w, book, root}
	l := project.Loaded{Root: root, Rulebook: book, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "example", Source: "book", Tags: []string{"part:go"}, Format: 1}}
	a := tracked(t, pw, l, index)
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords(), Rows: readers}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	a.Files = coreapi.ProjectNames{State: stateFile}
	return pw, l, a
}

// TestCheckRecordsTheToolsItFoundInTheStateFile: a check that read lint-a's
// config at 2.5.0 writes that row, tested, into an untracked state file and keeps
// the withdrawn list already in it; a file git tracks, or one whose tracking
// the run could not read, keeps its bytes; a second run that found the same
// writes nothing.
//
// Risk: the write dropped, or made where it must not be. Each case rests on
// one line: the first on the Found hook in AuditPlugins.read (no row without
// it), the second and third on the notOwn guard in stateChecks (a write over a
// tracked or unknown file without it), the fourth on StateWrite's skip of a
// file that already says the same.
func TestCheckRecordsTheToolsItFoundInTheStateFile(t *testing.T) {
	t.Parallel()
	state := jsonLine("format: 2\nwithdrawn:\n  - {source: book, read: \"2026-11-21\", releases: [0.9.0]}\n")
	row := model.StateTool{Name: "lint-a", Version: "2.5.0", Tested: true}
	for _, c := range []struct {
		name    string
		index   map[string]string
		noGit   bool
		written bool
	}{
		{name: "an untracked file gains the row", index: map[string]string{}, written: true},
		{name: "a tracked file keeps its bytes", index: map[string]string{stateFile: state}},
		{name: "a run that could not read git keeps the bytes", index: map[string]string{}, noGit: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := stateRecordWorld(t, state, c.index)
			if c.noGit {
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("no git here") }
			}
			if _, err := checkIn(t, w, l, a); err != nil {
				t.Fatal(err)
			}
			now, _ := w.File(l.Root, stateFile)
			if !c.written {
				if now != state || len(w.Writes) != 0 {
					t.Fatalf("the state file is %q after %d writes, want %q kept", now, len(w.Writes), state)
				}
				return
			}
			held, err := project.ParseState(stateFile, []byte(now))
			if err != nil || !slices.Equal(held.Tools, []model.StateTool{row}) || !slices.Equal(held.Releases("book"), []string{"0.9.0"}) || held.LastFetch != "2026-11-21" {
				t.Fatalf("the state file is %q (%v), want the row %+v, the withdrawn list and the fetch day kept", now, err, row)
			}
			writes := len(w.Writes)
			if _, err := checkIn(t, w, l, a); err != nil {
				t.Fatal(err)
			}
			if again, _ := w.File(l.Root, stateFile); again != now || len(w.Writes) != writes {
				t.Errorf("a second run that found the same: %d writes after %d, the file %q, want it kept as %q", len(w.Writes), writes, again, now)
			}
		})
	}
}

// TestCheckReadsAToolsConfigAtThePluginsFirstTarget: a plugin that serves prose
// and no source is asked for its config's entries at prose, so a config that is
// right holds and one that lacks an entry is a finding. Risk: every rule of a
// prose or SQL tool comes out as not checked, whatever its config says.
func TestCheckReadsAToolsConfigAtThePluginsFirstTarget(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		targets []plugin.Target
		key     string
		finding string
	}{
		"prose only, the entry there":       {targets: []plugin.Target{plugin.TargetProse}, key: "k"},
		"prose only, the entry missing":     {targets: []plugin.Target{plugin.TargetProse}, key: "other", finding: "go.errors.1"},
		"prose before source, the first is": {targets: []plugin.Target{plugin.TargetProse, plugin.TargetSource}, key: "k"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// bound at prose, which each plugin serves: no release ships a
			// binding at a target its plugin does not, and none is judged
			w, l, a := ruledRecordWorld(t, "", map[string]string{}, func(r *model.Rule) { r.Bindings[0].Target = model.TargetProse }, "lint-a")
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.Targets, p.Facts.ToolVersions = c.targets, ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				if in.Target != plugin.TargetProse {
					return plugin.EntriesResponse{}, &plugin.CallError{Code: plugin.CodeUnsupported, Path: "/target", Message: "this plugin serves prose only"}
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: c.key, On: true}}}, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if n, ok := rowOf(got, "lint-a"); ok {
				t.Errorf("the tool is not checked: %q", n.Msg)
			}
			f := ofKind(got, model.GateToolConfig)
			if (len(f) == 1) != (c.finding != "") || len(f) > 1 || len(f) == 1 && !strings.Contains(f[0].Msg, c.finding) {
				t.Errorf("the findings are %+v, want %q", f, c.finding)
			}
		})
	}
}
