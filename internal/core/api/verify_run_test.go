package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"reflect"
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

// pairSteps answers the runs of a job in turn: the good side first, then the
// bad side, which prints bad.
type pairSteps struct {
	port.Steps
	bad  string
	runs int
	// refusal, when set, is how every run step is refused before it starts
	refusal error
	// broken, when set, is how every run step fails in the scratch folder dir
	broken func(dir string) error
	// ports is the world's ports with these steps
	ports port.Ports
}

func (s *pairSteps) Bind(ctx context.Context, sc plugin.Scope) (port.StepRunner, error) {
	r, err := s.Steps.Bind(ctx, sc)
	if err != nil {
		return nil, err
	}
	return pairRunner{StepRunner: r, of: s, dir: sc.Scratch.Dir}, nil
}

type pairRunner struct {
	port.StepRunner
	of  *pairSteps
	dir string
}

func (r pairRunner) Run(ctx context.Context, round, step int, st plugin.Step) (plugin.Result, error) {
	if r.of.refusal != nil && st.Run != nil {
		return plugin.Result{}, r.of.refusal
	}
	if r.of.broken != nil && st.Run != nil {
		return plugin.Result{}, r.of.broken(r.dir)
	}
	res, err := r.StepRunner.Run(ctx, round, step, st)
	if err == nil && res.Kind == plugin.KindRun {
		r.of.runs++
		if r.of.runs%2 == 0 {
			res.Stdout = &plugin.Bytes{Text: new(r.of.bad)}
		}
	}
	return res, err
}

const verifyPin = ".gragas/pin.json"

// verifyWorld is a locked project whose one rule is bound to lint-b, with the
// project's own lint.json. The tool prints bad on the bad side of its example.
func verifyWorld(t *testing.T, loadsCode bool, bad string) (*explained, *pairSteps) {
	t.Helper()
	return verifyWorldOf(t, loadsCode, bad, verifyChange{})
}

// verifyChange is what a test changes in verifyWorld: the book, the release's
// files, the project's files and what the plugin says of itself.
type verifyChange struct {
	book    func(*model.Book)
	release func(map[string]string)
	files   map[string]string
	facts   func(*plugin.Tool)
	// refuses picks the fixtures of a run the plugin refuses, none when nil
	refuses func(fixtures []string) bool
	// fails makes every run's plan call fail
	fails bool
	// ends, when set, is how every run's plan call ends in the scratch folder dir
	ends func(dir string) error
	// reads, when set, is the plugin's reading of every run in the scratch folder dir
	reads func(dir string) plugin.FindingsResponse
	// folder is the pin's folder where it is not the repository's root
	folder string
}

func verifyWorldOf(t *testing.T, loadsCode bool, bad string, change verifyChange) (*explained, *pairSteps) {
	t.Helper()
	files := map[string]string{}
	if change.folder == "" {
		files = skipping(t)
		files["lint.json"] = "{}\n"
	}
	maps.Copy(files, change.files)
	e := explainWorldOfBook(t, func(b *model.Book) {
		bound := b.Rules[0].Bindings[0]
		bound.Tool, bound.Target, bound.Key, bound.Value, bound.Options = "lint-b", model.TargetSource, "wrap-errors", true, nil
		bound.Pair, bound.PairPath, bound.Tightens, bound.Rung = 1, "errors.go", "", 1
		b.Rules[0].Bindings = []model.Binding{bound}
		b.Rules = b.Rules[:1]
		b.Rules[0].Pairs = []model.Pair{{Number: 1, Target: model.TargetSource}}
		if change.book != nil {
			change.book(b)
		}
	}, func(release map[string]string) {
		release["pairs/base.errors.1/1/good.go"] = "package x\n"
		release["pairs/base.errors.1/1/bad.go"] = "package x // bad\n"
		if change.release != nil {
			change.release(release)
		}
	}, files)
	if change.folder != "" {
		e.files[change.folder+"/.gragas/lock.json"] = e.files[".gragas/lock.json"]
		e.root = e.Seed("/proj", e.files)
	}
	e.Instant(time.Date(2026, 12, 31, 1, 0, 0, 0, time.UTC))
	pl := servedBy(e.World, e.root, "b-lint", "1.0.0", "lint-b")
	pl.Facts.ResolveFrom, pl.Facts.CodeConfigs, pl.Facts.ConfigLoadsCode = nil, []string{}, new(loadsCode)
	pl.Facts.Config = &plugin.ToolConfig{Files: []string{"lint.json"}}
	pl.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-b", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	if change.facts != nil {
		change.facts(&pl.Facts)
	}
	plan := pl.OnPlan
	pl.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For != plugin.ForRun {
			return plan(in)
		}
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "lint-b", Argv: in.Fixtures}}}}, nil
	}
	if change.refuses != nil {
		pl.OnPlan = planRefusing(pl.OnPlan, change.refuses)
	}
	if change.fails {
		ok := pl.OnPlan
		pl.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			if in.For == plugin.ForRun {
				return plugin.PlanResponse{}, &plugin.CallError{Code: plugin.CodeBug, Message: "the plugin broke"}
			}
			return ok(in)
		}
	}
	if change.ends != nil {
		ok := pl.OnPlan
		pl.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			if in.For == plugin.ForRun {
				return plugin.PlanResponse{}, change.ends(*in.Scratch)
			}
			return ok(in)
		}
	}
	if change.reads != nil {
		pl.OnFindings = func(in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
			return change.reads(*in.Scratch), nil
		}
	}
	e.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "1.5.0"})
	e.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	e.ask.Plugins.Plugins = e.Ports().Plugins
	p := e.Ports()
	if _, err := coreapi.FetchAt(t.Context(), p, path.Join(string(e.root), change.folder), verifyPin, coreapi.FetchAsk{}); err != nil {
		t.Fatalf("fetch the release: %v", err)
	}
	s := &pairSteps{Steps: p.Steps, bad: bad}
	p.Steps = s
	s.ports = p
	return e, s
}

// TestVerifyProjectRunsThePairsOverTheProjectsConfig: the rule holds where the
// project's tool draws its finding on the bad example only, and does not hold,
// with the config file and the setting, where it draws none; either way the
// level of the run is said and the project is left as it was.
//
// Risk: verify answers from the config's text and runs no tool. Planted
// failure: VerifyProject hands no cell to its report.
func TestVerifyProjectRunsThePairsOverTheProjectsConfig(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		bad, answer string
		word        model.Word
	}{
		"holds":        {bad: "errors.go:1:wrap-errors:wrap the error\n", answer: model.VerifyHolds, word: model.Done},
		"doesn't hold": {answer: model.VerifyNotHolding, word: model.Findings},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, steps := verifyWorld(t, false, c.bad)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Rules) != 1 || got.Rules[0].Answer != c.answer || got.Word() != c.word {
				t.Fatalf("verify = %+v ending %q; want %s, %s", got, got.Word(), c.answer, c.word)
			}
			if want := (model.VerifyBreak{Tool: "lint-b", Files: []string{"lint.json"}, Setting: "wrap-errors"}); c.answer == model.VerifyNotHolding &&
				(len(got.Rules[0].Breaks) != 1 || !reflect.DeepEqual(got.Rules[0].Breaks[0], want)) {
				t.Errorf("breaks = %+v, want %+v", got.Rules[0].Breaks, want)
			}
			if len(got.Tools) != 1 || got.Tools[0].Level != model.Isolated || got.Tools[0].Version != "1.5.0" {
				t.Errorf("tools = %+v, want lint-b 1.5.0 said as run isolated", got.Tools)
			}
			for f, want := range e.files {
				if data, ok := e.File(e.root, f); !ok || data != want {
					t.Errorf("%s = %q, %v after verify; want it as it was", f, data, ok)
				}
			}
		})
	}
}

// TestVerifyProjectStartsNoHeldToolWhereTheMachineHasNoBlock: a tool whose
// config may load code, on a machine that gives no sandbox, is not run, its
// rule is not checked with the reason, and the answer is not ready.
//
// Risk: a config that is code runs outside the sandbox. Planted failure:
// verifyLevels holds no job to the sandbox.
func TestVerifyProjectStartsNoHeldToolWhereTheMachineHasNoBlock(t *testing.T) {
	t.Parallel()
	e, steps := verifyWorld(t, true, "")
	e.SandboxMissing(model.Sandboxed)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	want := "lint-b was not run: " + string(model.ReasonSandboxMissing)
	if len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || got.Rules[0].Why != want || got.Word() != model.NotReady {
		t.Errorf("verify = %+v ending %q; want not checked, %s, not ready", got, got.Word(), want)
	}
	if steps.runs != 0 {
		t.Errorf("the tool was started %d times, want none", steps.runs)
	}
}

// alsoBound adds to the book a copy of its first rule as id, bound to tool by
// key, and its pair to the release.
func alsoBound(id model.RuleID, tool, key string) verifyChange {
	return verifyChange{
		book: func(b *model.Book) {
			r := b.Rules[0]
			r.ID, r.Bindings = id, slices.Clone(r.Bindings)
			r.Bindings[0].Tool, r.Bindings[0].Key = tool, key
			b.Rules = append(b.Rules, r)
		},
		release: func(release map[string]string) {
			release["pairs/"+string(id)+"/1/good.go"] = "package x\n"
			release["pairs/"+string(id)+"/1/bad.go"] = "package x // bad\n"
		},
	}
}

// skipping is the pin of a project that takes the parts base and go, with
// skips.
func skipping(t *testing.T, skips ...model.Skip) map[string]string {
	t.Helper()
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0",
		Tags: model.DeclaredTags([]string{"base", "go"}, []string{"service"}), Format: 1})
	if err != nil {
		t.Fatal(err)
	}
	text := string(pin)
	if len(skips) > 0 {
		lines, err := json.Marshal(skips)
		if err != nil {
			t.Fatal(err)
		}
		text = strings.TrimSuffix(text, "\n}\n") + ",\n  \"skip\": " + string(lines) + "\n}\n"
	}
	return map[string]string{verifyPin: text}
}

// TestVerifyAsksOnlyTheRulesTheProjectTakes: a rule of a part the project does
// not take, or one the pin skips everywhere, is not judged, asks for no tool
// and leaves the closing word alone; one skipped at some paths only is judged;
// with no rule left the lists are empty, not null, and nothing is started.
//
// Risk: verify judges the whole release, and a project that holds all it took
// is answered not ready or with findings. Planted failure: verifyAsked answers
// every rule of the book.
func TestVerifyAsksOnlyTheRulesTheProjectTakes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		also  verifyChange
		skips []model.Skip
		rules []model.RuleID
		word  model.Word
	}{
		"a part it does not take": {also: alsoBound("rust.errors.1", "lint-w", "wrap-errors"), rules: []model.RuleID{"base.errors.1"}, word: model.Done},
		"a rule it skips": {
			also: alsoBound("base.errors.2", "lint-b", "no-such"), skips: []model.Skip{{Rule: "base.errors.2", Reason: "not ours"}},
			rules: []model.RuleID{"base.errors.1"}, word: model.Done,
		},
		"a rule it skips in one folder": {
			also: alsoBound("base.errors.2", "lint-b", "no-such"), skips: []model.Skip{{Rule: "base.errors.2", In: []string{"sub"}, Reason: "not ours"}},
			rules: []model.RuleID{"base.errors.1", "base.errors.2"}, word: model.Findings,
		},
		"no rule left": {skips: []model.Skip{{Rule: "base.errors.1", Reason: "not ours"}}, rules: []model.RuleID{}, word: model.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := c.also
			change.files = skipping(t, c.skips...)
			e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", change)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			rules := []model.RuleID{}
			for _, r := range got.Rules {
				rules = append(rules, r.Rule)
			}
			if !slices.Equal(rules, c.rules) || got.Rules == nil || got.Word() != c.word {
				t.Fatalf("verify = %+v ending %q; want the rules %v, %s", got, got.Word(), c.rules, c.word)
			}
			if len(c.rules) == 0 && (len(got.Tools) != 0 || steps.runs != 0) {
				t.Errorf("tools = %+v, %d runs; want none", got.Tools, steps.runs)
			}
			for _, tool := range got.Tools {
				if tool.Tool != "lint-b" {
					t.Errorf("%s is asked for, and no rule the project takes is bound to it", tool.Tool)
				}
			}
		})
	}
}

// TestVerifyRunsAFolderPairWhereThePluginTakesTrees: a pair whose sides are
// folders is run where the plugin's manifest says it takes them, and is not
// checked, saying so, where it does not.
//
// Risk: verify never tells the run that a plugin takes folders. Planted
// failure: planVerify sets Trees on no job.
func TestVerifyRunsAFolderPairWhereThePluginTakesTrees(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		takes       bool
		answer, why string
	}{
		"takes them": {takes: true, answer: model.VerifyHolds},
		"does not":   {answer: model.VerifyNotChecked, why: "the plugin of lint-b takes no pair of several files, so the pair is not run"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := verifyChange{release: func(release map[string]string) {
				delete(release, "pairs/base.errors.1/1/good.go")
				delete(release, "pairs/base.errors.1/1/bad.go")
				release["pairs/base.errors.1/1/good/errors.go"] = "package x\n"
				release["pairs/base.errors.1/1/bad/errors.go"] = "package x // bad\n"
			}}
			if c.takes {
				change.facts = func(m *plugin.Tool) { m.PairTrees, m.Needs = new(true), []string{plugin.FeaturePairTrees} }
			}
			e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", change)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Rules) != 1 || got.Rules[0].Answer != c.answer || got.Rules[0].Why != c.why {
				t.Errorf("verify = %+v; want %s %q", got, c.answer, c.why)
			}
		})
	}
}

// TestVerifyNamesAConfigByItsPathInTheRepository: with the pin in a subfolder,
// a config that does not hold a rule is named by its path from the
// repository's root, in the pin's folder or above it.
//
// Risk: the answer names a file the reader does not find. Planted failure: the
// break keeps the path the file was placed at.
func TestVerifyNamesAConfigByItsPathInTheRepository(t *testing.T) {
	t.Parallel()
	for name, config := range map[string]string{"in the pin's folder": "a/b/lint.json", "above it": "a/lint.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := verifyChange{folder: "a/b", files: map[string]string{"a/b/" + verifyPin: skipping(t)[verifyPin], config: "{}\n"}}
			e, steps := verifyWorldOf(t, false, "", change)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root)+"/a/b", verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Rules) != 1 || len(got.Rules[0].Breaks) != 1 || !slices.Equal(got.Rules[0].Breaks[0].Files, []string{config}) {
				t.Errorf("verify = %+v; want a break naming %s", got, config)
			}
		})
	}
}

// TestVerifyIsBusyWhileAnotherRunHoldsTheProject: a held root lock ends the
// verify busy, and nothing is run.
//
// Risk: two runs at once answered as a failure of verify. Planted failure:
// VerifyProject hands the lock's error on as it is.
func TestVerifyIsBusyWhileAnotherRunHoldsTheProject(t *testing.T) {
	t.Parallel()
	e, steps := verifyWorld(t, false, "")
	held, err := steps.ports.Lock.Take(t.Context(), e.root, model.RootLock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := steps.ports.Lock.Release(held); err != nil {
			t.Error(err)
		}
	})
	if _, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask); !errors.Is(err, coreapi.ErrVerifyBusy) || steps.runs != 0 {
		t.Errorf("verify = %v after %d runs; want busy and no run", err, steps.runs)
	}
}

// TestVerifyLeavesABindingWithNoWholePairNotChecked: a binding whose pair did
// not load is not checked, with the reason the pairs were read with, and does
// not end the run not ready: its tool is fine.
//
// Risk: one broken pair of the release leaves every project not ready.
// Planted failure: verifyOne takes it for a tool that was not run.
func TestVerifyLeavesABindingWithNoWholePairNotChecked(t *testing.T) {
	t.Parallel()
	change := verifyChange{release: func(release map[string]string) { delete(release, "pairs/base.errors.1/1/bad.go") }}
	e, steps := verifyWorldOf(t, false, "", change)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || got.Rules[0].Unrun || got.Word() != model.Done ||
		got.Rules[0].Why != "a pair holds one good.* and one bad.*" {
		t.Errorf("verify = %+v ending %q; want not checked for the missing bad side, done", got, got.Word())
	}
}

// TestVerifyNamesAndLevelsAToolWhoseJobIsSplit: where one example of a tool has
// the name of a config it runs as code, its job runs in two parts; every break
// still names the config by its path in the repository, and the tool shows the
// lower level the run had.
//
// Risk: the second part loses the file's name, and a tool that ran examples
// isolated is said to have run sandboxed. Planted failure: the jobs' paths are
// renamed in place, or the report keeps the last job's level.
func TestVerifyNamesAndLevelsAToolWhoseJobIsSplit(t *testing.T) {
	t.Parallel()
	change := alsoBound("base.errors.2", "lint-b", "no-such")
	book := change.book
	change.book = func(b *model.Book) {
		book(b)
		b.Rules[1].Bindings[0].PairPath = "lint.config.js"
	}
	change.folder = "a/b"
	change.files = map[string]string{"a/b/" + verifyPin: skipping(t)[verifyPin], "a/b/lint.json": "{}\n"}
	change.facts = func(m *plugin.Tool) { m.CodeConfigs = []string{"lint.config.js"} }
	e, steps := verifyWorldOf(t, false, "", change)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root)+"/a/b", verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	var files [][]string
	for _, r := range got.Rules {
		for _, b := range r.Breaks {
			files = append(files, b.Files)
		}
	}
	if want := [][]string{{"a/b/lint.json"}, {"a/b/lint.json"}}; !reflect.DeepEqual(files, want) {
		t.Errorf("verify = %+v; want both rules broken, naming %v", got, want)
	}
	if len(got.Tools) != 1 || got.Tools[0].Level != model.Isolated || steps.runs != 4 {
		t.Errorf("tools = %+v after %d runs; want lint-b said isolated after 4", got.Tools, steps.runs)
	}
}

// TestVerifyLeavesABindingThatNamesNoPairNotChecked: a binding with no pair at
// all leaves its rule not checked, naming itself, and alone or beside one that
// passed does not end the run not ready.
//
// Risk: a release that holds such a binding leaves every project that takes it
// not ready, with nothing to mend. Planted failure: the cell that says "no
// pair" is counted as a run that was missed.
func TestVerifyLeavesABindingThatNamesNoPairNotChecked(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pair   int
		beside bool
		why    string
	}{
		"alone":                  {why: "a binding of no-pair-key names no pair"},
		"beside one that passed": {beside: true, why: "a binding of no-pair-key names no pair"},
		"a pair and no path":     {pair: 1, why: "a binding of no-pair-key names no pair_path"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := verifyChange{book: func(b *model.Book) {
				none := b.Rules[0].Bindings[0]
				none.Key, none.Pair, none.PairPath = "no-pair-key", tc.pair, ""
				if tc.beside {
					b.Rules[0].Bindings = append(b.Rules[0].Bindings, none)
					return
				}
				b.Rules[0].Bindings = []model.Binding{none}
			}}
			e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", change)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || got.Rules[0].Unrun || got.Word() != model.Done ||
				got.Rules[0].Why != tc.why {
				t.Errorf("verify = %+v ending %q; want not checked for the binding with no pair, done", got, got.Word())
			}
		})
	}
}

// planRefusing has plan refuse a run whose fixtures refused picks out.
func planRefusing(plan func(plugin.PlanRequest) (plugin.PlanResponse, error), refused func(fixtures []string) bool) func(plugin.PlanRequest) (plugin.PlanResponse, error) {
	return func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For == plugin.ForRun && refused(in.Fixtures) {
			return plugin.PlanResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "settings.custom is not run"}
		}
		return plan(in)
	}
}

// TestVerifyAnswersTheOtherToolsWhereAPluginRefusesItsConfig: a plugin that
// refuses a tool's input leaves that tool's rules not checked, with what it
// said, and the run not ready; the rules of another tool are answered.
//
// Risk: one config a plugin refuses takes every answer away. Planted failure:
// verify hands the run the findings read as prove's is.
func TestVerifyAnswersTheOtherToolsWhereAPluginRefusesItsConfig(t *testing.T) {
	t.Parallel()
	change := alsoBound("base.errors.2", "lint-w", "wrap-errors")
	change.files = skipping(t)
	change.files["lint-w.json"] = "{}\n"
	e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", change)
	other := servedBy(e.World, e.root, "w-lint", "1.0.0", "lint-w")
	other.Facts.ResolveFrom, other.Facts.CodeConfigs, other.Facts.ConfigLoadsCode = nil, []string{}, new(false)
	other.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-w", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	other.Facts.Config = &plugin.ToolConfig{Files: []string{"lint-w.json"}}
	e.SeedTool("lint-w", model.Found{Path: "/tools/lint-w", Version: "1.5.0"})
	other.OnPlan = planRefusing(other.OnPlan, func([]string) bool { return true })
	e.ask.Plugins.Plugins = e.Ports().Plugins
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(got.Rules) != 2 || got.Rules[0].Answer != model.VerifyHolds || got.Rules[1].Answer != model.VerifyNotChecked ||
		!strings.Contains(got.Rules[1].Why, "settings.custom is not run") || !got.Rules[1].Unrun || got.Word() != model.NotReady {
		t.Errorf("verify = %+v ending %q; want the first to hold, the second not checked with the refusal, not ready", got, got.Word())
	}
}

// TestVerifyAnswersTheExamplesBesideARefusedOne: an example a plugin refuses
// costs its own rule alone.
//
// Risk: one example of a tool takes the answers of all its rules. Planted
// failure: a refused batch ends the run.
func TestVerifyAnswersTheExamplesBesideARefusedOne(t *testing.T) {
	t.Parallel()
	change := alsoBound("base.errors.2", "lint-b", "wrap-errors")
	book := change.book
	change.book = func(b *model.Book) {
		book(b)
		b.Rules[1].Bindings[0].PairPath = "refused.go"
	}
	change.refuses = func(fixtures []string) bool {
		return slices.ContainsFunc(fixtures, func(f string) bool { return strings.HasSuffix(f, "refused.go") })
	}
	e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", change)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(got.Rules) != 2 || got.Rules[0].Answer != model.VerifyHolds || got.Rules[1].Answer != model.VerifyNotChecked ||
		!strings.Contains(got.Rules[1].Why, "settings.custom is not run") || got.Word() != model.NotReady {
		t.Errorf("verify = %+v ending %q; want the first to hold and the second not checked with the refusal", got, got.Word())
	}
}

// TestVerifyStopsAskingAPluginThatRefusesEveryExample: where the first three
// examples run alone are refused in their batch's words, no more is asked, and
// every rule of the tool shows those words.
//
// Risk: a refused config is asked about once for each rule bound to the tool.
// Planted failure: verify's fault is equal to no other.
func TestVerifyStopsAskingAPluginThatRefusesEveryExample(t *testing.T) {
	t.Parallel()
	change := fiveBound()
	asked := 0
	change.refuses = func([]string) bool { asked++; return true }
	e, steps := verifyWorldOf(t, false, "", change)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if asked != 4 {
		t.Errorf("the plugin was asked %d times, want the batch and three cases alone", asked)
	}
	for _, r := range got.Rules {
		if r.Answer != model.VerifyNotChecked || !strings.Contains(r.Why, "settings.custom is not run") {
			t.Errorf("rule %+v; want not checked with the refusal", r)
		}
	}
	if len(got.Rules) != 5 {
		t.Errorf("%d rules answered, want 5", len(got.Rules))
	}
}

// fiveBound is verifyWorld with five rules bound to its tool, whose examples
// one batch holds.
func fiveBound() verifyChange {
	ids := []model.RuleID{"base.errors.2", "base.errors.3", "base.errors.4", "base.errors.5"}
	return verifyChange{book: func(b *model.Book) {
		for _, id := range ids {
			alsoBound(id, "lint-b", "wrap-errors").book(b)
		}
		// one path each, so one batch holds them all
		for i := range b.Rules {
			b.Rules[i].Bindings[0].PairPath = fmt.Sprintf("errors%d.go", i)
		}
	}, release: func(release map[string]string) {
		for _, id := range ids {
			alsoBound(id, "lint-b", "wrap-errors").release(release)
		}
	}}
}

// TestVerifyStopsAskingAPluginThatSaysItsToolRanOverNoExample: a plugin whose
// reason names the scratch folder, which is another for each run, gives one
// reason all the same, so no more is asked after the first three examples.
//
// Risk: such a tool is run once for each rule bound to it. Planted failure: the
// reason is taken as it came.
func TestVerifyStopsAskingAPluginThatSaysItsToolRanOverNoExample(t *testing.T) {
	t.Parallel()
	change := fiveBound()
	asked := 0
	change.reads = func(dir string) plugin.FindingsResponse {
		asked++
		return plugin.FindingsResponse{Why: new("no project in " + dir)}
	}
	e, steps := verifyWorldOf(t, false, "", change)
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if asked != 4 {
		t.Errorf("the plugin was asked %d times, want the batch and three cases alone", asked)
	}
	for _, r := range got.Rules {
		if r.Answer != model.VerifyNotChecked || !strings.Contains(r.Why, "no project in the scratch folder") {
			t.Errorf("rule %+v; want not checked with the plugin's reason", r)
		}
	}
	if len(got.Rules) != 5 {
		t.Errorf("%d rules answered, want 5", len(got.Rules))
	}
}

// TestVerifyEndsInAnErrorWhereItsRunIsCancelled: a plugin's call that ends
// because the run was cancelled leaves no rule "not checked".
//
// Risk: an interrupted verify answers as a finished one. Planted failure: a
// failed read is a case's fault whatever the context says.
func TestVerifyEndsInAnErrorWhereItsRunIsCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	change := verifyChange{refuses: func([]string) bool { cancel(); return true }}
	e, steps := verifyWorldOf(t, false, "", change)
	if got, err := coreapi.VerifyProject(ctx, steps.ports, string(e.root), verifyPin, e.ask); err == nil {
		t.Errorf("verify = %+v; want an error", got)
	}
}

// unsafeHome is how host refuses a step whose Home has no safe folder.
type unsafeHome struct{}

func (unsafeHome) Error() string        { return "the temp folder is inside the work tree /proj" }
func (unsafeHome) Is(target error) bool { return target == port.ErrRefused }

// TestVerifyEndsWhereGragasRefusesAStep: a step gragas refuses before it starts
// is not the plugin's word on a config, so the run ends in the refusal's words,
// says it of no example, and has one refused run in the journal.
//
// Risk: the refusal is journalled once a case, or the run goes on with a
// refusal no journal holds. Planted failure: it is a case's fault.
func TestVerifyEndsWhereGragasRefusesAStep(t *testing.T) {
	t.Parallel()
	change := alsoBound("base.errors.2", "lint-b", "wrap-errors")
	e, steps := verifyWorldOf(t, false, "", change)
	steps.refusal = unsafeHome{}
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), unsafeHome{}.Error()) {
		t.Fatalf("verify = %+v, %v; want the refusal", got, err)
	}
	if said := fmt.Sprintf("%+v", got); strings.Contains(said, unsafeHome{}.Error()) {
		t.Errorf("an answer holds the refusal that ended the run: %s", said)
	}
	runs, err := steps.ports.FileJournal.Runs(e.root)
	if err != nil {
		t.Fatal(err)
	}
	refused := 0
	for _, r := range runs {
		if strings.Contains(string(r.Extra), `"refused"`) {
			refused++
		}
	}
	if refused != 1 {
		t.Errorf("the journal holds %d refused runs, want one", refused)
	}
}

// TestVerifyLeavesARuleNotCheckedWhereItsPluginFails: a plugin's call that
// fails, as over a control character in a config, is answered as its refusal
// is.
//
// Risk: a failed read takes every answer away. Planted failure: verify takes a
// refusal alone for a case's fault.
func TestVerifyLeavesARuleNotCheckedWhereItsPluginFails(t *testing.T) {
	t.Parallel()
	e, steps := verifyWorldOf(t, false, "", verifyChange{fails: true})
	got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || !strings.Contains(got.Rules[0].Why, "the plugin broke") || got.Word() != model.NotReady {
		t.Errorf("verify = %+v ending %q; want not checked with the failure, not ready", got, got.Word())
	}
}

// crash is a crashed module's error, as the plugin host lays it out.
type crash struct{ why, log string }

func (c crash) Error() string        { return c.Crashed(func(part string) string { return part }) }
func (c crash) Is(target error) bool { return target == port.ErrTrap }
func (c crash) Crashed(say func(string) string) string {
	return port.ErrTrap.Error() + ": " + say(c.why) + "; its log ends " + say(c.log)
}

// TestVerifyNamesNoScratchFolderInAnAnswer: however a read ends, refused or
// failed, at a call or at a step, or finished and not counted, the answer says
// why and holds the name of the scratch folder nowhere, since that name differs
// from run to run.
//
// Risk: two runs of verify over one project answer in other words. Planted
// failure: the cause, the plugin's reason or a finding's path is said as it came.
func TestVerifyNamesNoScratchFolderInAnAnswer(t *testing.T) {
	t.Parallel()
	names := func(p string) plugin.FindingsResponse {
		return plugin.FindingsResponse{Ran: true, Findings: []plugin.Finding{{Key: "wrap-errors", Message: "wrap the error", Path: &p}}}
	}
	for name, c := range map[string]struct {
		call, step func(dir string) error
		read       func(dir string) plugin.FindingsResponse
		says       string
	}{
		"a tool that did not run": {says: "the plugin says the tool did not run over the examples: no lint.json in the scratch folder", read: func(dir string) plugin.FindingsResponse {
			return plugin.FindingsResponse{Why: new("no " + dir + "/lint.json in " + dir)}
		}},
		"a tool that did not run on Windows": {says: "did not run over the examples: no lint.json in the scratch folder", read: func(dir string) plugin.FindingsResponse {
			return plugin.FindingsResponse{Why: new(strings.ReplaceAll("no "+dir+"/lint.json in "+dir, "/", "\\"))}
		}},
		"a finding on the folder itself":  {says: "a finding names the scratch folder, outside the folder", read: names},
		"a finding on a path that climbs": {says: "a finding names ../x.go: ", read: func(dir string) plugin.FindingsResponse { return names(dir + "/../x.go") }},
		"a refusal": {says: "the plugin refused the input (round 0): the plugin answered refused at /config/0: lint.json in the scratch folder is not run", call: func(dir string) error {
			return &plugin.CallError{Code: plugin.CodeRefused, Path: "/config/0", Message: dir + "/lint.json in " + dir + " is not run"}
		}},
		"a refusal that lists": {says: "/config/0: lint.json is not run", call: func(dir string) error {
			return &plugin.CallError{Code: plugin.CodeRefused, Message: dir, Refusals: []plugin.Refusal{{Path: "/config/0", Message: dir + "/lint.json is not run"}}}
		}},
		"a failed call": {says: "the read failed (round 0): the plugin answered bug: the plugin broke in the scratch folder", call: func(dir string) error {
			return &plugin.CallError{Code: plugin.CodeBug, Message: "the plugin broke in " + dir}
		}},
		"a broken answer": {says: "the plugin's answer is not one at /steps: no step in the scratch folder", call: func(dir string) error {
			return &plugin.AnswerError{Path: "/steps", Why: "no step in " + dir}
		}},
		"a crash": {says: "the plugin's module crashed: unreachable; its log ends cannot read lint.json", call: func(dir string) error {
			return crash{why: "unreachable", log: "cannot read " + dir + "/lint.json"}
		}},
		"a step's folder that is gone": {says: "the read failed (round 0, step 0): open the scratch folder: file does not exist", step: func(dir string) error {
			return fmt.Errorf("the scratch folder %q: %w", dir, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist})
		}},
		"a step's file": {says: "write a/b.ts: file does not exist", step: func(dir string) error {
			return fmt.Errorf("the file a/b.ts the step places: %w", &fs.PathError{Op: "write", Path: dir + "/a/b.ts", Err: fs.ErrNotExist})
		}},
		"a step's file on Windows": {says: `write a\b.ts: file does not exist`, step: func(dir string) error {
			return &fs.PathError{Op: "write", Path: strings.ReplaceAll(dir+"/a/b.ts", "/", `\`), Err: fs.ErrNotExist}
		}},
		"an end of no such type": {says: "the read failed (round 0): " + port.ErrGrant.Error(), call: func(string) error { return port.ErrGrant }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			scratch := ""
			seen := func(of func(string) error) func(string) error {
				if of == nil {
					return nil
				}
				return func(dir string) error { scratch = dir; return of(dir) }
			}
			change := verifyChange{ends: seen(c.call)}
			if c.read != nil {
				change.reads = func(dir string) plugin.FindingsResponse { scratch = dir; return c.read(dir) }
			}
			e, steps := verifyWorldOf(t, false, "", change)
			steps.broken = seen(c.step)
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if scratch == "" || len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || !strings.Contains(got.Rules[0].Why, c.says) {
				t.Errorf("verify in %q = %+v; want not checked, saying %q", scratch, got, c.says)
			}
			if all := fmt.Sprintf("%+v", got); strings.Contains(strings.ReplaceAll(all, `\`, "/"), scratch) {
				t.Errorf("the answer names the scratch folder %s: %s", scratch, all)
			}
		})
	}
}
