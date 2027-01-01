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
