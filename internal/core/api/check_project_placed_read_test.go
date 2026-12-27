package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// scratchReads is a step runner whose read answers with the file of that name
// in the scratch folder, as the host's does.
type scratchReads struct {
	port.Steps
	tree port.Tree
}

func (s scratchReads) Bind(ctx context.Context, scope plugin.Scope) (port.StepRunner, error) {
	r, err := s.Steps.Bind(ctx, scope)
	return scratchRunner{StepRunner: r, tree: s.tree, dir: model.Root(scope.Scratch.Dir)}, err
}

type scratchRunner struct {
	port.StepRunner
	tree port.Tree
	dir  model.Root
}

func (r scratchRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	if s.Read == nil {
		return r.StepRunner.Run(ctx, round, step, s)
	}
	res := plugin.Result{Round: round, Step: step, Kind: plugin.KindRead, Files: []plugin.File{}}
	data, err := r.tree.Read(r.dir, s.Read.Glob)
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	text := string(data)
	res.Files = append(res.Files, plugin.File{Path: s.Read.Glob, Data: plugin.Bytes{Text: &text}})
	return res, err
}

// readsScratch gives check what mirrors a read's files, and a runner that
// reads them.
func readsScratch(p *port.Ports, a *coreapi.ProjectAsk) {
	a.Plugins.Tree, a.Plugins.Writer = p.Tree, p.Writer
	a.Plugins.OpenHistory = func() (port.History, error) { return p.History, nil }
	a.Plugins.Steps = scratchReads{Steps: a.Plugins.Steps, tree: p.Tree}
}

// readsPlaced is reads with a tool that is run with the placed file, so check
// reads that file's entries through the plugin.
func readsPlaced(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := reads(w, root)
	p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "standin.conf", Argv: []string{"--config", "{file}"}}}
	return p
}

// boundStandin gives the release's rulebook one rule that standin holds, so
// check has a binding to read the placed file's entries for.
func boundStandin(t *testing.T) func(string) string {
	t.Helper()
	return func(book string) string {
		t.Helper()
		const rules = `"rules": [`
		if !strings.Contains(book, rules) {
			t.Fatal("the stand-in bundle has another shape now: plant this again")
		}
		return strings.Replace(book, rules, rules+`{"id": "go.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
			"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
			"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
	}
}

// readsProjectFile is a stand-in that reads glob before its entries, and
// refuses them where the file it was given holds refused.
func readsProjectFile(glob, refused string, tracked map[string]string) func(*porttest.World, model.Root) *porttest.StandinPlugin {
	return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := readsPlaced(w, root)
		readsTheProject(p)
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		w.SeedRepo(root, porttest.Repo{Index: tracked})
		at := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
		p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			at = at.Add(time.Second)
			w.Instant(at)
			if len(in.Have) > 0 {
				return plugin.PlanResponse{Final: true}, nil
			}
			w.SeedRead(glob, nil)
			return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: glob}}}}, nil
		}
		entries := p.OnEntries
		p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			for _, r := range in.Have {
				for _, f := range r.Files {
					if strings.Contains(*f.Data.Text, refused) {
						return plugin.EntriesResponse{}, &plugin.CallError{Code: plugin.CodeUnsupported, Message: "the project's " + f.Path + " changes what the tool runs"}
					}
				}
			}
			return entries(in)
		}
		return p
	}
}

// TestCheckDoesNotHoldARuleTheProjectsFileTurnsOff: the plugin that would
// refuse a config for a file beside it at the root refuses a placed one for
// the same file, so the entries are not held and check says they were not.
// Planted: no root match (the two refused rows red).
func TestCheckDoesNotHoldARuleTheProjectsFileTurnsOff(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, glob, refused string
		files               map[string]string
		notRead             bool
	}{
		{name: "a member of the project's manifest", glob: "package.json", refused: `"knip"`,
			files: map[string]string{"package.json": `{"knip": {"rules": {}}}`}, notRead: true},
		{name: "an ignore file that names something", glob: ".lycheeignore", refused: "example",
			files: map[string]string{".lycheeignore": "example.org\n"}, notRead: true},
		{name: "a cache file that holds something", glob: ".lycheecache", refused: "http",
			files: map[string]string{".lycheecache": "http://a.test,200,1\n"}, notRead: true},
		{name: "neither there", glob: "package.json", refused: `"knip"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{
				own:     "d on\n", // the placed file is read where the project has settings
				files:   c.files,
				install: readsProjectFile(c.glob, c.refused, c.files),
				bundle:  boundStandin(t),
				wrap:    readsScratch,
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := placedSaid(got)
			if notRead := strings.Contains(said, "the project's "+c.glob+" changes what the tool runs"); notRead != c.notRead {
				t.Errorf("check said %q, want the entries refused %v", said, c.notRead)
			}
			if !c.notRead && said != "" {
				t.Errorf("check said %q, want nothing", said)
			}
		})
	}
}
