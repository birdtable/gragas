package audit_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

const followTasks = `version: '3'
env:
  GOFLAGS: -count=1
set: [pipefail]
tasks:
  push:
    deps: [lint]
    cmds:
      - task: unit
      - '{{.TASK_EXE}} lint'
      - cmd: go vet ./...
        ignore_error: true
  lint:
    cmds: ['golangci-lint run | tee log']
  unit:
    env: {UPDATE_GOLDEN: 1}
    cmds: [go test ./...]
`

func followGates(hook string, repo fstest.MapFS, makes audit.MakeRead) audit.Followed {
	in := audit.TierInput{Repo: repo, Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}}}
	return audit.Follow(audit.FollowInput{
		Interpreters: interpreters(),
		Gates:        []audit.GateText{{File: "hooks/pre-push", Text: hook, Errexit: true}},
		Read:         func(name string) (string, error) { data, err := repo.ReadFile(name); return string(data), err },
		Target:       audit.GateTargets(in, makes),
	})
}

func TestAHookIsFollowedIntoATaskOfTheTaskfile(t *testing.T) {
	t.Parallel()
	got := followGates("task push", fstest.MapFS{"Taskfile.yml": {Data: []byte(followTasks)}}, nil)
	want := []string{"golangci-lint run", "tee log", "go test ./...", "golangci-lint run", "tee log", "~go vet ./..."}
	if !slices.Equal(said(got), want) || len(got.Lost) != 0 {
		t.Fatalf("steps %q, lost %q, want %q", said(got), lost(got), want)
	}
	if vars := got.Steps[2].Vars; !slices.Equal(vars, []string{"GOFLAGS=-count=1", "UPDATE_GOLDEN=1"}) {
		t.Errorf("vars %q", vars)
	}
	none := followGates("task nothing", fstest.MapFS{"Taskfile.yml": {Data: []byte(followTasks)}}, nil)
	if want := []string{"Taskfile.yml has no task nothing"}; !slices.Equal(lost(none), want) {
		t.Errorf("lost %q, want %q", lost(none), want)
	}
}

func TestARecipeLineIsReadAsMakeHandsItToTheShell(t *testing.T) {
	t.Parallel()
	recipes := map[string][]string{
		"check": {"@go vet $(PKGS); echo $$OUT", "-eslint .", "$(MAKE) unit"},
		"unit":  {"go test ./..."},
	}
	got := followGates("make check", fstest.MapFS{}, func(name string) (string, []string, []string, string) {
		return "Makefile", nil, recipes[name], ""
	})
	want := []string{"~go vet ${TEMPLATE}", "echo ${TEMPLATE}", "~eslint .", "go test ./..."}
	if !slices.Equal(said(got), want) || len(got.Lost) != 0 {
		t.Errorf("steps %q, lost %q, want %q", said(got), lost(got), want)
	}
}
