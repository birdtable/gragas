package coreapi

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// stepScope is the scope of a step of tool in a folder that reached the
// sandboxed level, its floor isolated, and note its Note.
func stepScope(tool string, note error) plugin.Scope {
	return plugin.Scope{
		Manifest: plugin.Tool{Tool: tool, Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0 <2.0.0", VersionArgv: []string{"--version"}}}}},
		Root:     "/work/a", Floor: plugin.LevelIsolated,
		Note: func(_ context.Context, n plugin.Noted) error {
			if n.VersionAsk {
				return nil
			}
			return note
		},
		Scratch: model.Scratch{Dir: "/scratch/a", Level: model.Sandboxed, Seconds: 60},
	}
}

// serving is a world where each of tools is found and has run.
func serving(t *testing.T, tools ...string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	for _, tool := range tools {
		w.SeedTool(tool, model.Found{Path: "/fake/" + tool, Version: "1.2.3"})
		w.SeedRan(tool)
	}
	return w
}

// TestAToolIsNamedByTheLevelItsStepRanAt: a tool is named once a step of it
// ran below the sandboxed level, once however many did, in order; one whose
// steps all ran behind the block, or never started, is not. A scope's own Ran
// still hears every step.
//
// Risk: a blocked tool said to have had the account's own rights, or a tool
// that had them left out.
func TestAToolIsNamedByTheLevelItsStepRanAt(t *testing.T) {
	t.Parallel()
	iso, sand := plugin.LevelIsolated, plugin.LevelSandboxed
	type step struct {
		tool  string
		level plugin.Level
		note  error
	}
	full := errors.New("the journal is full")
	for name, c := range map[string]struct {
		steps []step
		want  []string
		heard int
	}{
		"nothing ran":               {},
		"behind the block":          {steps: []step{{tool: "lint-a", level: sand}}, heard: 1},
		"without it":                {steps: []step{{tool: "lint-a", level: iso}}, want: []string{"lint-a"}, heard: 1},
		"two steps of one tool":     {steps: []step{{tool: "lint-a", level: iso}, {tool: "lint-a", level: iso}}, want: []string{"lint-a"}, heard: 2},
		"a step on each side":       {steps: []step{{tool: "lint-a", level: iso}, {tool: "lint-a", level: sand}}, want: []string{"lint-a"}, heard: 2},
		"two tools, one blocked":    {steps: []step{{tool: "lint-b", level: sand}, {tool: "lint-a", level: iso}}, want: []string{"lint-a"}, heard: 2},
		"two tools, by their names": {steps: []step{{tool: "lint-b", level: iso}, {tool: "lint-a", level: iso}}, want: []string{"lint-a", "lint-b"}, heard: 2},
		"noted and never started":   {steps: []step{{tool: "lint-a", level: iso, note: full}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run, named := UnblockedSteps(serving(t, "lint-a", "lint-b").Ports().Steps)
			heard := 0
			for i, st := range c.steps {
				s := stepScope(st.tool, st.note)
				s.Ran = func(plugin.Level) { heard++ }
				r, err := run.Bind(t.Context(), s)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := r.Run(t.Context(), 1, i, plugin.Step{Run: &plugin.Run{Program: st.tool, Level: &st.level}}); !errors.Is(err, st.note) {
					t.Fatalf("step %d of %s = %v, want %v", i, st.tool, err, st.note)
				}
			}
			if got := named(); !slices.Equal(got, c.want) {
				t.Errorf("named %q, want %q", got, c.want)
			}
			if heard != c.heard {
				t.Errorf("the scope's own Ran heard %d steps, want %d", heard, c.heard)
			}
		})
	}
}

// TestStepsStartedSideBySideAreNamed: the steps of rounds started at once, of
// several tools, name every tool, each once, while the names are read.
//
// Risk: two steps that end together lose a name, or end the run.
func TestStepsStartedSideBySideAreNamed(t *testing.T) {
	t.Parallel()
	tools := []string{"lint-a", "lint-b", "lint-c", "lint-d"}
	run, named := UnblockedSteps(serving(t, tools...).Ports().Steps)
	var starts []func(context.Context) (plugin.Result, error)
	for _, tool := range tools {
		r, err := run.Bind(t.Context(), stepScope(tool, nil))
		if err != nil {
			t.Fatal(err)
		}
		st := plugin.Step{Run: &plugin.Run{Program: tool}}
		round, _, err := r.Ready(t.Context(), 1, []plugin.Step{st, st, st, st})
		if err != nil || round == nil {
			t.Fatalf("Ready of %s = %v, %v", tool, round, err)
		}
		for i := range 4 {
			starts = append(starts, func(ctx context.Context) (plugin.Result, error) { return round.Start(ctx, i) })
		}
	}
	if got := named(); len(got) != 0 {
		t.Fatalf("named %q before any step was started", got)
	}
	var all sync.WaitGroup
	for _, start := range starts {
		all.Go(func() {
			if _, err := start(t.Context()); err != nil {
				t.Error(err)
			}
			named()
		})
	}
	all.Wait()
	if got := named(); !slices.Equal(got, tools) {
		t.Errorf("named %q, want %q", got, tools)
	}
}

// TestADocumentSaysWhichToolsRanWithoutTheBlock: the member stands first, in
// each entry of a document that is a list, and is not there with no tool.
//
// Risk: a list says nothing, or an empty member is read as a run that was held.
func TestADocumentSaysWhichToolsRanWithoutTheBlock(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		doc, want string
		tools     []string
	}{
		"an object":     {doc: "{\n  \"a\": 1\n}\n", tools: []string{"lint-a", "lint-b"}, want: "{\n  \"ran_without_block\": [\"lint-a\",\"lint-b\"],\n  \"a\": 1\n}\n"},
		"a list":        {doc: `[{"a":1},{}]`, tools: []string{"lint-a"}, want: `[{"ran_without_block":["lint-a"],"a":1},{"ran_without_block":["lint-a"]}]`},
		"no tool":       {doc: `{"a":1}`, want: `{"a":1}`},
		"a bare string": {doc: `"a"`, tools: []string{"lint-a"}, want: `"a"`},
	} {
		if got, err := SayUnblocked([]byte(c.doc), c.tools); err != nil || string(got) != c.want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, c.want)
		}
	}
}
