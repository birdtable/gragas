package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

type leftSteps struct{ port.Steps }

func (leftSteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	return leftRunner{}, nil
}

type leftRunner struct{ emptyRunnerOf }

type emptyRunnerOf struct{ port.StepRunner }

func (leftRunner) Tool() model.Found         { return model.Found{Version: "1.0.0"} }
func (leftRunner) Granted(plugin.Step) error { return nil }
func (leftRunner) LeftOut() []string         { return []string{"folder-a is left out", "folder-b is left out"} }
func (leftRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	return plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}}, nil
}

type failingEntries struct {
	port.Plugin
	err error
}

func (failingEntries) Manifest() plugin.Tool { return plugin.Tool{Tool: "lint-a"} }

func (failingEntries) Plan(context.Context, plugin.PlanRequest) (plugin.PlanResponse, error) {
	return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "lint-a"}}}, Final: true}, nil
}

func (p failingEntries) Entries(context.Context, plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return plugin.EntriesResponse{}, p.err
}

// TestACheckThatCannotReadAConfigNamesTheFoldersLeftOut: the failed read of
// a project's check says them, and a read that passes says nothing of them.
func TestACheckThatCannotReadAConfigNamesTheFoldersLeftOut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		err  error
	}{{"a failed read", errors.New("exit 7")}, {"a read that passes", nil}} {
		w := porttest.NewWorld(t)
		root := w.Seed("/repo", map[string]string{"a.json": "{}"})
		ports := w.Ports()
		r := pluginRead{root: root, tree: ports.Tree, writer: ports.Writer, sandbox: kept{ports.Sandbox}, steps: leftSteps{},
			history: func() (port.History, error) { return ports.History, nil }, reads: NewReads(ports.Lock)}
		_, err := r.entries(t.Context(), failingEntries{err: c.err}, "lint-a", plugin.TargetSource, "a.json", []byte("{}"))
		if c.err == nil {
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			continue
		}
		if !errors.Is(err, c.err) && !strings.Contains(err.Error(), "exit 7") {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, want := range []string{"could not read the config", "folder-a is left out", "folder-b is left out"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", c.name, err, want)
			}
		}
	}
}
