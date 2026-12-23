package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// configExampleWorld is the prove world of two bound rules, go.errors.1's
// example placed at at and go.errors.3's at its own path, with a manifest that
// lists configs as its code_configs.
func configExampleWorld(t *testing.T, at string, configs ...string) proveWorld {
	t.Helper()
	rules, files := twoBoundRules()
	pw := newProveWorld(t, strings.Replace(rules, "pair_path: errors.go", "pair_path: "+at, 1), files)
	pw.standin.Facts.CodeConfigs = configs
	pw.steps.bad += at + ":1:wrap-errors:wrap the error\n"
	return pw
}

// levelsOf is the levels of the folders that held a file at path, each with
// how many fixtures lay in the folder.
func levelsOf(pw proveWorld, path string) (levels []model.Level, beside int) {
	for _, pr := range pw.w.Prepared {
		if slices.ContainsFunc(pr.Fixtures, func(f model.File) bool { return f.Path == path }) {
			levels = append(levels, pr.Level)
			beside += len(pr.Fixtures) - 1
		}
	}
	return levels, beside
}

// floorsMatch is whether every step was bound with the floor of the folder it
// runs in, and how many were bound to a sandboxed one.
func floorsMatch(pw proveWorld) (match bool, sandboxed int) {
	match = true
	for _, sc := range pw.steps.scopes {
		want := plugin.LevelIsolated
		if sc.Scratch.Level == model.Sandboxed {
			want = plugin.LevelSandboxed
			sandboxed++
		}
		match = match && sc.Floor == want
	}
	return match, sandboxed
}

// raisedIn is the tool and the path of each case got says it raised.
func raisedIn(got coreapi.Proved) (out []string) {
	for _, c := range got.Planned {
		if c.Raised != "" {
			out = append(out, c.Tool+" "+c.Raised)
		}
	}
	return out
}

// secondAt is where go.errors.3's example is placed.
func secondAt(t *testing.T) string {
	t.Helper()
	_, rest, ok := strings.Cut(secondBoundRule, "pair_path: ")
	at, _, _ := strings.Cut(rest, "\n")
	if !ok || at == "" {
		t.Fatal("the second rule names no pair path")
	}
	return at
}

// TestAnExampleWithAToolsConfigNameIsRunSandboxed: an example placed at a name
// the manifest lists in code_configs, in any folder and any case, is run in a
// sandboxed folder on both sides and in no other, with no level given and with
// isolated given; the other rule's example is run at the level asked, never in
// one folder with it. Both are proven, and the run says which one was raised.
// Risk: the tool runs the example as its config at a level that does not hold
// it, or as the config of another example.
func TestAnExampleWithAToolsConfigNameIsRunSandboxed(t *testing.T) {
	t.Parallel()
	other := secondAt(t)
	for _, at := range []string{"lint.config.go", "sub/deep/lint.config.go", "Lint.Config.go"} {
		for _, isNamed := range []bool{false, true} {
			pw := configExampleWorld(t, at, "other.config.go", "lint.config.go")
			ask := proveAsk(pw.root, true)
			ask.LevelNamed = isNamed
			got, err := coreapi.Prove(t.Context(), pw.ports, ask)
			if err != nil {
				t.Fatal(err)
			}
			held, beside := levelsOf(pw, at)
			if !slices.Equal(held, []model.Level{model.Sandboxed, model.Sandboxed}) || beside != 0 {
				t.Errorf("%s: placed at %v beside %d others, want sandboxed twice and alone", at, held, beside)
			}
			if rest, _ := levelsOf(pw, other); !slices.Equal(rest, []model.Level{model.Isolated, model.Isolated}) {
				t.Errorf("%s: the other example was placed at %v, want isolated twice", at, rest)
			}
			if match, n := floorsMatch(pw); !match || n != 2 {
				t.Errorf("%s: %d steps were bound sandboxed, each at its folder's level: %t; want 2 and true", at, n, match)
			}
			if got.Word != model.Done || !slices.Equal(raisedIn(got), []string{"lint-a " + at}) {
				t.Errorf("%s: got %s, raised %+v, want done and the one example", at, got.Word, raisedIn(got))
			}
			for _, c := range got.Cells {
				want := model.ProofIsolated
				if strings.HasPrefix(c.Binding, "go.errors.1#") {
					want = model.ProofSandboxed
				}
				if c.Reached != want {
					t.Errorf("%s: the cell %s reached %q, want %q", at, c.Binding, c.Reached, want)
				}
			}
		}
	}
}

// TestAnExampleWithAToolsConfigNameIsNotRunWithoutASandbox: on a machine that
// gives no sandbox the example is placed in no folder and its cell is not run,
// sandbox missing, with isolated given by name too; the other rule is proven,
// and the sandbox's own line is told. Risk: the example falls back to the
// lower level.
func TestAnExampleWithAToolsConfigNameIsNotRunWithoutASandbox(t *testing.T) {
	t.Parallel()
	const at = "lint.config.go"
	pw := configExampleWorld(t, at, at)
	pw.w.SandboxMissing(model.Sandboxed)
	var told []string
	ask := named(pw.root, true)
	ask.Hint = func(line string) { told = append(told, line) }
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if levels, _ := levelsOf(pw, at); len(levels) != 0 {
		t.Errorf("the example was placed at %v, want in no folder", levels)
	}
	i := slices.IndexFunc(got.Cells, func(c model.Cell) bool { return strings.HasPrefix(c.Binding, "go.errors.1#") })
	if i < 0 || got.Cells[i].Result != model.TruthNotRun || got.Cells[i].Reason != model.ReasonSandboxMissing || got.Cells[i].Reached != "" {
		t.Errorf("the cells are %+v, want go.errors.1 not run, sandbox missing", got.Cells)
	}
	if r, _ := cellOf(got.Cells, "go.errors.3"); r != model.TruthPass || got.Word != model.Findings || len(told) != 2 {
		t.Errorf("go.errors.3 is %q, the word %s and %q was told, want pass, findings and two lines, the plugin's and the sandbox's", r, got.Word, told)
	}
}

// TestAnExampleIsRunAtTheLevelAskedWhereNoNameIsListed: with an empty list
// and with names that are not the example's, both examples share a
// folder at the level asked and nothing is raised; at the sandboxed level
// asked nothing is raised either. Risk: a rulebook that needs no sandbox asks
// for one.
func TestAnExampleIsRunAtTheLevelAskedWhereNoNameIsListed(t *testing.T) {
	t.Parallel()
	const at = "lint.config.go"
	for name, configs := range map[string][]string{"empty": {}, "another": {"config.go", "lint.config.go.bak"}} {
		pw := configExampleWorld(t, at, configs...)
		got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
		if err != nil {
			t.Fatal(err)
		}
		if levels, beside := levelsOf(pw, at); !slices.Equal(levels, []model.Level{model.Isolated, model.Isolated}) || beside != 2 || len(raisedIn(got)) != 0 || got.Word != model.Done {
			t.Errorf("%s: placed at %v beside %d, raised %+v, %s; want isolated twice beside the other, none and done", name, levels, beside, raisedIn(got), got.Word)
		}
	}
	pw := configExampleWorld(t, at, at)
	ask := named(pw.root, true)
	ask.Level = model.Sandboxed
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil || len(raisedIn(got)) != 0 || got.Word != model.Done {
		t.Errorf("sandboxed: %v, raised %+v, %s; want none and done", err, raisedIn(got), got.Word)
	}
}

// TestARaisedExampleIsPlannedAndKeptAsAnyOther: a dry run names the raised
// example, and once proven its cell is fresh, so a second run runs nothing and
// raises nothing. Risk: a cell keyed by a level it was not run at is run again
// for ever, or kept once its level changed.
func TestARaisedExampleIsPlannedAndKeptAsAnyOther(t *testing.T) {
	t.Parallel()
	const at = "lint.config.go"
	pw := configExampleWorld(t, at, at)
	want := []string{"lint-a " + at}
	plan, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil || plan.Run != 2 || !slices.Equal(raisedIn(plan), want) {
		t.Fatalf("the plan is %+v, %v; want two cases and %+v", plan, err, want)
	}
	if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true)); err != nil {
		t.Fatal(err)
	}
	again, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil || again.Run != 0 || again.Kept != 2 || !again.Current || len(raisedIn(again)) != 0 {
		t.Errorf("the second plan is %+v, %v; want nothing to run and two kept", again, err)
	}
	pw.standin.Facts.CodeConfigs = []string{}
	moved, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil || moved.Run == 0 {
		t.Errorf("with the name no longer listed the plan is %+v, %v; want the example run again", moved, err)
	}
}

// unlistedLink is what a run says of lint-a when its plugin names no config
// files and no level was given.
func unlistedLink(stands bool) []model.ProveLink {
	return []model.ProveLink{{Tool: "lint-a", Unlisted: true, Unnamed: true, Stands: stands}}
}

// TestAPluginThatNamesNoConfigFilesIsNotRunWithNoLevelGiven: with no
// code_configs in the manifest and no level given, no example is placed and no
// step is bound, the tool is named and the run does not end done, on an apply
// and on a dry run; a result of an earlier run stays and is said to stand.
// Risk: a missing field is read as an empty list.
func TestAPluginThatNamesNoConfigFilesIsNotRunWithNoLevelGiven(t *testing.T) {
	t.Parallel()
	pw := configExampleWorld(t, "a.go")
	pw.standin.Facts.CodeConfigs = nil
	dry, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil || dry.Run != 0 || dry.Current || !slices.Equal(dry.Linked, unlistedLink(false)) {
		t.Errorf("the plan is %+v, %v; want nothing to run, the tool named and not current", dry, err)
	}
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if held, _ := levelsOf(pw, "a.go"); len(held) != 0 || len(pw.steps.scopes) != 0 {
		t.Errorf("the example was placed at %v and %d steps were bound, want neither", held, len(pw.steps.scopes))
	}
	if len(got.Cells) != 0 || got.Word != model.Findings || !slices.Equal(got.Linked, unlistedLink(false)) {
		t.Errorf("got %+v, want no cell, findings and the tool named", got)
	}

	pw = configExampleWorld(t, "a.go")
	pw.standin.Facts.CodeConfigs = nil
	if _, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true)); err != nil {
		t.Fatal(err)
	}
	bare := proveAsk(pw.root, true)
	bare.Run, bare.Force = "prove-bare", true
	got, err = coreapi.Prove(t.Context(), pw.ports, bare)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := cellOf(got.Cells, "go.errors.1"); !ok || r != model.TruthPass || got.Word != model.Findings || !slices.Equal(got.Linked, unlistedLink(true)) {
		t.Errorf("got %q of %+v, want the cell as it was, said to stand, and findings", r, got)
	}
}

// TestAPluginThatNamesNoConfigFilesIsRunAtTheLevelGiven: with no code_configs
// in the manifest a level given by name is the level every example is run at,
// isolated and sandboxed, and both rules are proven. Risk: a person who chose
// the level cannot prove a rulebook of their own.
func TestAPluginThatNamesNoConfigFilesIsRunAtTheLevelGiven(t *testing.T) {
	t.Parallel()
	for _, level := range []model.Level{model.Isolated, model.Sandboxed} {
		pw := configExampleWorld(t, "a.go")
		pw.standin.Facts.CodeConfigs = nil
		ask := named(pw.root, true)
		ask.Level = level
		got, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil {
			t.Fatal(err)
		}
		if held, _ := levelsOf(pw, "a.go"); !slices.Equal(held, []model.Level{level, level}) || len(got.Cells) != 2 || got.Word != model.Done {
			t.Errorf("%s: placed at %v, got %+v, want that level twice and two cells proven", level, held, got)
		}
		var want []model.ProveLink
		if level == model.Isolated {
			want = []model.ProveLink{{Tool: "lint-a", Unlisted: true}}
		}
		if !slices.Equal(got.Linked, want) {
			t.Errorf("%s: the tools named are %+v, want %+v", level, got.Linked, want)
		}
	}
}

// TestAListedExampleOfALinkedToolIsRunSandboxed: a tool that loads from a
// folder of the project and lists a config name has its example at that name
// run in a sandboxed folder and in no other with the isolated level given, and
// in none with no level given. Risk: the level given for the folder takes the
// example below its own.
func TestAListedExampleOfALinkedToolIsRunSandboxed(t *testing.T) {
	t.Parallel()
	for _, given := range []bool{true, false} {
		pw := linkedWorld(t, map[string]string{"lint-a": "2.5.0", "typescript": "6.0.3"}, true)
		pw.standin.Facts.CodeConfigs = []string{"errors.go"}
		ask := proveAsk(pw.root, true)
		ask.LevelNamed = given
		var want []model.Level
		if given {
			want = []model.Level{model.Sandboxed, model.Sandboxed}
		}
		got, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil {
			t.Fatal(err)
		}
		var held []model.Level // of the folders with the link, which lint-b's have not
		for _, pr := range pw.w.Prepared {
			if pr.Resolve != (model.Link{}) {
				held = append(held, pr.Level)
			}
		}
		if _, ran := cellOf(got.Cells, "go.errors.1"); !slices.Equal(held, want) || ran != given {
			t.Errorf("level given %v: placed at %v with a cell %v, want %v and %v", given, held, ran, want, given)
		}
	}
}
