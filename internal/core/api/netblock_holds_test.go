package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// allHeld is a scripted sandbox whose settings hold every program behind the
// block: it reaches the level it is asked.
type allHeld struct{ scriptedSandbox }

func (*allHeld) Floor() model.Level { return model.Sandboxed }

func (h *allHeld) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	sc, err := h.scriptedSandbox.Prepare(ctx, p)
	sc.Level = p.Level
	return sc, err
}

// TestWithTheBlockSetAReadOfADataConfigIsHeld: a read with a config that is
// data, of a plugin that says its configs load no code, and a read with no
// config, are prepared and run at the sandboxed level. Risk: a read runs
// outside the block because of what its config is called.
func TestWithTheBlockSetAReadOfADataConfigIsHeld(t *testing.T) {
	t.Parallel()
	for name, configs := range map[string][]plugin.Config{
		"a data config": {{Path: "a.json", Data: &plugin.Bytes{Text: new("{}\n")}}},
		"no config":     {},
	} {
		oneStep := func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			if len(in.Have) > 0 {
				return plugin.PlanResponse{Final: true}, nil
			}
			return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "ast-grep", Argv: []string{"scan"}}}}}, nil
		}
		_, a, _ := auditWorld(t, someEntry, oneStep)
		sb := &allHeld{}
		a.Sandbox = sb
		call, _, _ := coreapi.PluginAuditEntries(a, nil)("ast-grep")
		if _, err := call(t.Context(), plugin.PlanRequest{Config: configs, For: plugin.ForConfig, Target: plugin.TargetSource}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(sb.prepared) != 1 || sb.prepared[0].Level != model.Sandboxed {
			t.Errorf("%s: prepared %+v, want one folder at sandboxed", name, sb.prepared)
		}
	}
}

// TestWithTheBlockSetARecordingOfADataConfigIsHeld: a recording of a data
// config of a plugin that loads none is prepared and run at the sandboxed
// level.
func TestWithTheBlockSetARecordingOfADataConfigIsHeld(t *testing.T) {
	t.Parallel()
	no := false
	w, root := recordWorld(t, listsT, func(m *plugin.Tool) { m.ConfigLoadsCode = &no })
	w.SeedStep("t", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	w.Seed("/repo", map[string]string{"a.json": "{}\n"})
	ports := w.Ports()
	sb := &allHeld{}
	ports.Sandbox = sb
	ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: true, Config: []string{"a.json"}}
	_, ref, err := coreapi.PluginRecord(t.Context(), ports, ask)
	if err != nil || ref != nil {
		t.Fatalf("PluginRecord: %v, refusal %+v", err, ref)
	}
	if len(sb.prepared) != 1 || sb.prepared[0].Level != model.Sandboxed {
		t.Errorf("prepared %+v, want one folder at sandboxed", sb.prepared)
	}
}

// TestWithTheBlockSetProveRunsAtTheSandboxedLevel: prove asked at either
// level, named or not, prepares no folder below sandboxed, its version find
// among them, and each cell says it was reached at sandboxed. Risk: a result
// says a level its run was not held at.
func TestWithTheBlockSetProveRunsAtTheSandboxedLevel(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*coreapi.ProveAsk){
		"no level given": func(*coreapi.ProveAsk) {},
		"isolated named": func(a *coreapi.ProveAsk) { a.LevelNamed = true },
		"sandboxed":      func(a *coreapi.ProveAsk) { a.Level, a.LevelNamed = model.Sandboxed, true },
	} {
		pw := configExampleWorld(t, "lint.config.go")
		pw.w.SandboxHoldsAll()
		ask := proveAsk(pw.root, true)
		change(&ask)
		got, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if below := slices.ContainsFunc(pw.w.Prepared, func(p model.Prepare) bool { return p.Level != model.Sandboxed }); below || len(pw.w.Prepared) == 0 {
			t.Errorf("%s: prepared %+v, want every folder at sandboxed", name, pw.w.Prepared)
		}
		for _, c := range got.Cells {
			if c.Reached != model.ProofSandboxed {
				t.Errorf("%s: the cell %s reached %q, want sandboxed", name, c.Binding, c.Reached)
			}
		}
		if len(got.Cells) == 0 {
			t.Errorf("%s: no cell, want each case proven", name)
		}
	}
}

var _ port.Sandbox = (*allHeld)(nil)

// noBlock is allHeld on a system that gives no block.
type noBlock struct{ allHeld }

func (*noBlock) Prepare(context.Context, model.Prepare) (model.Scratch, error) {
	return model.Scratch{}, fmt.Errorf("this system gives none: %w", port.ErrUnavailable)
}

// TestWithTheBlockSetAReadWithNoBlockEndsAsSandboxMissing: a plugin's read on
// a system with no block is "sandbox missing", and nothing runs. Risk: a read
// fails with no word of what is missing.
func TestWithTheBlockSetAReadWithNoBlockEndsAsSandboxMissing(t *testing.T) {
	t.Parallel()
	ran := false
	_, a, _ := auditWorld(t, someEntry, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		ran = true
		return plugin.PlanResponse{Final: true}, nil
	})
	a.Sandbox = &noBlock{}
	call, _, _ := coreapi.PluginAuditEntries(a, nil)("ast-grep")
	_, err := call(t.Context(), plugin.PlanRequest{Config: []plugin.Config{}, For: plugin.ForConfig, Target: plugin.TargetSource})
	if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "sandbox missing") || ran {
		t.Errorf("a read with no block: %v, planned %v; want sandbox missing, nothing run", err, ran)
	}
}

// ownRefusal is a Steps whose every run answers err, as a runner does that
// did not start or did not finish a program.
type ownRefusal struct {
	port.Steps
	err error
	cut bool
}

func (o ownRefusal) Bind(ctx context.Context, s plugin.Scope) (port.StepRunner, error) {
	r, err := o.Steps.Bind(ctx, s)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return refusingRunner{r, o.err, o.cut}, nil
}

type refusingRunner struct {
	port.StepRunner
	err error
	cut bool
}

// Run answers err, and with none the runner's own result, cut where cut says.
func (r refusingRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	if r.err != nil {
		return plugin.Result{}, r.err
	}
	res, err := r.StepRunner.Run(ctx, round, step, s)
	if err != nil {
		return res, fmt.Errorf("%w", err)
	}
	res.Cut = &r.cut
	return res, nil
}

// TestWithTheBlockSetAReadWhoseRunFailedMayBeTheBlocks: a read of a config
// that ran a program and that the plugin then could not answer says, once,
// the block may be the cause and what the way out is, whether the run exited
// non-zero or 0, was cut at its cap or ended by a limit. A read that ran
// nothing, one whose runner refused the program or was not ready for it, which
// says its own way out, and any read with the setting none, say what they
// said. Risk: gragas check ends not ready with no word of the
// setting that stops it.
// Planted: the block named only after a run that exited non-zero (the row of
// the run that ended 0 red).
func TestWithTheBlockSetAReadWhoseRunFailedMayBeTheBlocks(t *testing.T) {
	t.Parallel()
	const own = "no rule list was printed"
	for name, row := range map[string]struct {
		held, idle, cut bool
		exit            int
		runner          error
		want            int
	}{
		"held, the run failed":             {held: true, exit: 2, want: 1},
		"held, the run ended 0":            {held: true, want: 1},
		"held, the run was cut at its cap": {held: true, cut: true, want: 1},
		"held, nothing ran":                {held: true, idle: true},
		"held, the run was ended":          {held: true, runner: errors.New(own), want: 1},
		"held, the runner refused":         {held: true, runner: fmt.Errorf("%s: %w", own, port.ErrRefused)},
		"held, the runner was not ready":   {held: true, runner: fmt.Errorf("%s: %w", own, port.ErrStepNotReady)},
		"held, the runner named the block": {held: true, runner: fmt.Errorf("%s: %w", own, port.ErrMayBeTheBlock), want: 1},
		"not held":                         {exit: 2},
	} {
		oneStep := func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			if row.idle || len(in.Have) > 0 {
				return plugin.PlanResponse{Final: true}, nil
			}
			return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "ast-grep", Argv: []string{"scan"}}}}}, nil
		}
		refuses := func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{}, errors.New(own)
		}
		w, a, _ := auditWorld(t, refuses, oneStep)
		ran := plugin.Result{Kind: plugin.KindRun, Exit: &row.exit}
		if row.cut {
			ran = plugin.Result{Kind: plugin.KindRun, Cut: &row.cut}
		}
		w.SeedStep("ast-grep", ran)
		if row.held {
			a.Sandbox = &allHeld{}
		}
		if row.runner != nil {
			a.Steps = ownRefusal{Steps: a.Steps, err: row.runner}
		}
		call, _, _ := coreapi.PluginAuditEntries(a, nil)("ast-grep")
		_, err := call(t.Context(), auditRequest("{}\n"))
		if err == nil || !strings.Contains(err.Error(), own) || strings.Count(err.Error(), model.MayBeTheBlock) != row.want {
			t.Errorf("%s: %v; want the plugin's words, and the block named %d times", name, err, row.want)
		}
	}
}

// TestWithTheBlockSetAProofRunThatDidNotRunMayBeTheBlocks: a findings run that
// the plugin says did not run names the block as a cause it may have, and with
// the setting none it does not. Risk: a person told to mend what the run says
// has nothing to mend.
func TestWithTheBlockSetAProofRunThatDidNotRunMayBeTheBlocks(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{true, false} {
		pw := newProveWorldOf(t, proveBookValue(), nil)
		if held {
			pw.w.SandboxHoldsAll()
		}
		pw.standin.OnFindings = func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
			return plugin.FindingsResponse{Ran: false, Why: new("could not open the cache"), Findings: []plugin.Finding{}}, nil
		}
		got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
		said := fmt.Sprint(err)
		for _, f := range got.Findings {
			said += " " + f.Msg
		}
		if !strings.Contains(said, "could not open the cache") || strings.Contains(said, model.MayBeTheBlock) != held {
			t.Errorf("held %v: %q; want the plugin's reason, and the block named: %v", held, said, held)
		}
	}
}

// TestWithTheBlockSetAReadWhoseCauseIsKnownNamesNoBlock: a read that ran a
// program and then ended over a file git does not track, or in a read step of
// gragas's own, or in a call over its limit of time, says that cause and not
// that the block may be it. Risk: a
// person takes the block from every tool for a cause it is not.
func TestWithTheBlockSetAReadWhoseCauseIsKnownNamesNoBlock(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		unlisted bool
		overTime bool
		want     string
	}{
		"a file git does not track":             {want: "is not given to a read of"},
		"the tracked files could not be listed": {unlisted: true, want: "the tracked files could not be listed"},
		"a call over its limit of time":         {overTime: true, want: "went over its limit of time"},
	} {
		plan := func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			if len(in.Have) > 0 {
				if row.overTime {
					return plugin.PlanResponse{}, &plugin.LimitError{What: plugin.LimitTime}
				}
				return plugin.PlanResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "a.json is not there"}
			}
			return plugin.PlanResponse{Steps: []plugin.Step{
				{Run: &plugin.Run{Program: "ast-grep", Argv: []string{"scan"}}},
				{Read: &plugin.Read{Glob: "a.json"}},
			}}, nil
		}
		w, a, _ := auditWorld(t, someEntry, plan)
		w.SeedRead("a.json", nil)
		w.Track(a.Root)
		w.SeedRepo(a.Root, porttest.Repo{Index: map[string]string{}})
		ports := w.Ports()
		a.Sandbox, a.Tree, a.Writer = &allHeld{}, ports.Tree, ports.Writer
		a.OpenHistory = func() (port.History, error) {
			if row.unlisted {
				return nil, errors.New("no index")
			}
			return ports.History, nil
		}
		call, _, _ := coreapi.PluginAuditEntries(a, nil)("ast-grep")
		_, err := call(t.Context(), auditRequest("{}\n"))
		if err == nil || !strings.Contains(err.Error(), row.want) || strings.Contains(err.Error(), model.MayBeTheBlock) {
			t.Errorf("%s: %v; want %q and no word of the block", name, err, row.want)
		}
	}
}

// pastLimitError is a run that a time or memory limit ended.
type pastLimitError struct{}

func (pastLimitError) Error() string          { return "the run was past its deadline" }
func (pastLimitError) NotRun() (string, bool) { return "not run: its deadline was hit", true }

// TestWithTheBlockSetEveryEndOfAProofRunMayBeTheBlocks: a proof run that a
// limit ended, one whose step printed more than its cap and one whose findings
// call answered an error each say that the block may be the cause, and with the
// setting none none of them does. Risk: a person told to raise a limit or mend
// a plugin where the block is why.
func TestWithTheBlockSetEveryEndOfAProofRunMayBeTheBlocks(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		runner       error
		cut          bool
		call         error
		always, held string
	}{
		"a time or memory limit": {runner: pastLimitError{}, held: "the run was past its deadline"},
		"an output limit":        {cut: true, always: "printed more than the cap"},
		"a findings call":        {call: errors.New("the answer is broken"), always: "the answer is broken"},
	} {
		for _, held := range []bool{true, false} {
			pw := newProveWorldOf(t, proveBookValue(), nil)
			if held {
				pw.w.SandboxHoldsAll()
			}
			if row.call != nil {
				pw.standin.OnFindings = func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
					return plugin.FindingsResponse{}, row.call
				}
			}
			pw.ports.Steps = ownRefusal{Steps: pw.ports.Steps, err: row.runner, cut: row.cut}
			got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
			said := fmt.Sprint(err)
			for _, f := range got.Findings {
				said += " " + f.Msg
			}
			want := row.always
			if held {
				want += row.held
			}
			if !strings.Contains(said, want) || strings.Contains(said, model.MayBeTheBlock) != held ||
				strings.Count(said, model.MayBeTheBlock) > 1 || !held && row.held != "" && strings.Contains(said, row.held) {
				t.Errorf("%s, held %v: %q; want %q, and the block named: %v", name, held, said, want, held)
			}
		}
	}
}
