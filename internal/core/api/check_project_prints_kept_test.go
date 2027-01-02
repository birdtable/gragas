package coreapi_test

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const keptOwn = "d on\n"

// printingSteps counts the runs of the project's own config and has each print
// name the folder it ran in, as a tool's print of its config may.
type printingSteps struct {
	port.Steps
	mu   *sync.Mutex
	runs *int
	// ran is called after each such run.
	ran func()
}

func (s printingSteps) Bind(ctx context.Context, scope plugin.Scope) (port.StepRunner, error) {
	r, err := s.Steps.Bind(ctx, scope)
	return printingRunner{r, s, scope.Scratch.Dir}, err
}

type printingRunner struct {
	port.StepRunner
	of     printingSteps
	folder string
}

func (r printingRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	got, err := r.StepRunner.Run(ctx, round, step, s)
	if err != nil || s.Run == nil || s.Run.Stdin == nil || *s.Run.Stdin.Text != keptOwn {
		return got, err
	}
	r.of.mu.Lock()
	defer r.of.mu.Unlock()
	*r.of.runs++
	printed := "read in " + r.folder
	got.Stdout = &plugin.Bytes{Text: &printed}
	if r.of.ran != nil {
		r.of.ran()
	}
	return got, nil
}

// printsCheck is one check of a project whose own config imports lib.cfg, by a
// plugin that needs built-results: the runs of the tool over that config, and
// the prints compare was handed of it. changed, when set, is the text lib.cfg
// holds once the tool has run.
func printsCheck(t *testing.T, changed string, unkept bool) (runs int, handed []string) {
	t.Helper()
	files := map[string]string{"standin.yml": keptOwn, "lib.cfg": "one\n"}
	tracked := maps.Clone(files)
	tracked[".gragas/presets/standin/standin.conf"] = presetKeys + keptOwn
	with := readsProjectFile("*.cfg", "never written", tracked)
	built := []string{`"warning": false, `, `"warning": false, "config_loads_code": false, "config": {"files": ["standin.yml"]}, `, `, "own": "project.json"`, "", `"provides": ["entries", "build"]`, `"provides": ["entries", "build", "compare"]`}
	var mu sync.Mutex
	var world *porttest.World
	var home model.Root
	_, _, err := placedProject{manifest: built, files: files, bundle: boundStandin(t),
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			a.Plugins.Tree, a.Plugins.Writer, a.Plugins.OpenHistory = p.Tree, p.Writer, a.OpenHistory
			steps := printingSteps{Steps: a.Plugins.Steps, mu: &mu, runs: &runs}
			if changed != "" {
				steps.ran = func() {
					if err := world.Ports().Writer.Replace(home, "lib.cfg", []byte(changed)); err != nil {
						t.Error(err)
					}
				}
			}
			a.Plugins.Steps = steps
		},
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			world, home = w, root
			p := with(w, root)
			p.Facts.Build.Own = nil
			p.Facts.Setting = nil
			p.Facts.Config.Files = []string{"standin.yml"}
			p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
			if unkept {
				// a run that writes a cache is never used again
				p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCacheVars)
				p.Facts.Programs[0].Found.CacheVars = []string{"STANDIN_CACHE"}
			}
			plan := p.OnPlan
			p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
				out, err := plan(in)
				if len(in.Have) == 0 && len(in.Config) > 0 && in.Config[0].Path == "standin.yml" {
					out.Steps = append(out.Steps, plugin.Step{Run: &plugin.Run{Program: "standin", Argv: []string{"--version"}, Stdin: in.Config[0].Data}})
				}
				return out, err
			}
			p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				for _, r := range in.Results {
					if r.Stdout != nil && r.Stdout.Text != nil {
						handed = append(handed, *r.Stdout.Text)
					}
				}
				return plugin.CompareResponse{}, nil
			}
			return p
		}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	return runs, handed
}

// TestCheckRunsTheToolOnceForTheSameRead: the audit reads the project's own
// config, and what compare is handed of it is what that read printed, with no
// second run.
// Risk: every check pays for each of the tool's runs twice.
func TestCheckRunsTheToolOnceForTheSameRead(t *testing.T) {
	t.Parallel()
	runs, handed := printsCheck(t, "", false)
	if runs != 1 || len(handed) != 1 {
		t.Errorf("the tool ran %d times and compare was handed %q; want one run, handed once", runs, handed)
	}
}

// TestCheckRunsTheToolAnewWhereAnImportedFileChanged: a file the config
// imports changes after the first read, so that read's prints are not used.
// Risk: compare judges the project by what it held before.
func TestCheckRunsTheToolAnewWhereAnImportedFileChanged(t *testing.T) {
	t.Parallel()
	if runs, handed := printsCheck(t, "two\n", false); runs != 2 {
		t.Errorf("the tool ran %d times and compare was handed %q; want two runs", runs, handed)
	}
}

// TestAKeptPrintThatNamesItsFolderComparesAsARunDoes: a print that names the
// folder it was made in is handed on as it was printed, and compare is handed
// what a second run would have given it.
// Risk: a kept print is rewritten, or differs from the tool's own.
func TestAKeptPrintThatNamesItsFolderComparesAsARunDoes(t *testing.T) {
	t.Parallel()
	once, kept := printsCheck(t, "", false)
	twice, ran := printsCheck(t, "", true)
	if once != 1 || twice != 2 {
		t.Fatalf("the tool ran %d times kept and %d unkept; want %s and %s", once, twice, strconv.Itoa(1), strconv.Itoa(2))
	}
	if !slices.Equal(kept, ran) || len(kept) != 1 || !strings.HasPrefix(kept[0], "read in /") {
		t.Errorf("compare was handed %q kept and %q of a second run", kept, ran)
	}
}
