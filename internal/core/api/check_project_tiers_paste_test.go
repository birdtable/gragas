package coreapi_test

import (
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAProjectThatWritesWhatTheFirstFindingSaysHasNoTierFinding: the finding of
// a Taskfile that is not there prints one; written as printed, with the hook and
// the CI job its comments ask for, the tier contract finds nothing.
//
// Risk: a user meets the contract in rounds, one word at a time.
func TestAProjectThatWritesWhatTheFirstFindingSaysHasNoTierFinding(t *testing.T) {
	t.Parallel()
	known := coreapi.TierSystems(coreapi.LoadTiers(embedded(t).Ports().Assets))
	if len(known) < 2 {
		t.Fatalf("want two known systems: %q", known)
	}
	for name, systems := range map[string]string{"no system declared": "", "two systems": strings.Join(known[:2], " ")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := fstest.MapFS{"go.mod": {Data: []byte("module example.com/a\n")}}
			if systems != "" {
				repo[coreapi.SystemsFile] = &fstest.MapFile{Data: []byte(systems)}
			}
			first := tierFindings(t, repo)
			if len(first) != 1 {
				t.Fatalf("want one finding: %v", first)
			}
			_, printed, ok := strings.Cut(first[0], "\n")
			if !ok {
				t.Fatalf("it prints no file: %q", first[0])
			}
			repo["Taskfile.yml"] = &fstest.MapFile{Data: []byte(printed + "\n")}
			repo["hooks/pre-push"] = &fstest.MapFile{Data: []byte("exec task pre-push\n")}
			repo[".github/workflows/ci.yml"] = &fstest.MapFile{Data: []byte("on: [push, pull_request]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task landing\n")}
			if got := tierFindings(t, repo); len(got) != 0 {
				t.Errorf("the printed file is not enough:\n%s\n\n%s", strings.Join(got, "\n"), printed)
			}
		})
	}
}

// TestACommandThatIsNearAMemberIsNamedAsOne: go test is seen and is no tests
// member, and the fix gives the entries that are.
//
// Risk: a user who runs their tests is told they have none.
func TestACommandThatIsNearAMemberIsNamedAsOne(t *testing.T) {
	t.Parallel()
	got := strings.Join(tierFindings(t, fstest.MapFS{
		"go.mod":       {Data: []byte("module example.com/a\n")},
		"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  full:\n    cmds: [go test ./...]\n")},
	}), "\n")
	for _, want := range []string{
		"the task full has no tests member: it runs go test, which does not count; gotestsum or hatch tests does",
		`- {cmd: 'log="$(mktemp)" && gotestsum -- ./... | tee "$log" && ! grep -q "DONE 0 tests" "$log"', set: [pipefail], timeout: 10m}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("it does not say %q:\n%s", want, got)
		}
	}
}

// TestATaskfileWithNoTierIsToldEachTaskWhole: a project with tasks of its own
// and none of the tiers gets every tier's task at once, and adding them as
// printed leaves no tier finding.
//
// Risk: the members come at the run after the tasks.
func TestATaskfileWithNoTierIsToldEachTaskWhole(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"go.mod":                   {Data: []byte("module example.com/a\n")},
		"Taskfile.yml":             {Data: []byte("version: '3'\ntasks:\n  test:\n    cmds: [go test ./...]\n")},
		"hooks/pre-push":           {Data: []byte("exec task pre-push\n")},
		".github/workflows/ci.yml": {Data: []byte("on: [push, pull_request]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task landing\n")},
	}
	file := string(repo["Taskfile.yml"].Data)
	for _, f := range tierFindings(t, repo) {
		_, printed, ok := strings.Cut(f, "\n")
		if !ok {
			t.Fatalf("it prints no task: %q", f)
		}
		file += printed + "\n"
	}
	repo["Taskfile.yml"] = &fstest.MapFile{Data: []byte(file)}
	if got := tierFindings(t, repo); len(got) != 0 {
		t.Errorf("the printed tasks are not enough:\n%s\n\n%s", strings.Join(got, "\n"), file)
	}
}

// TestTheLintLineIsThePluginsWhereItNamesASetting: the pasted row reads the
// placed setting, and a release that places none leaves the row as it is.
//
// Risk: a pasted row that holds the tool's own defaults.
func TestTheLintLineIsThePluginsWhereItNamesASetting(t *testing.T) {
	t.Parallel()
	const placed, plain = "golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml", "golangci-lint run --allow-parallel-runners ./..."
	line := placed
	table := coreapi.LoadTiers(embedded(t).Ports().Assets)
	in := func() model.ProjectCheck {
		return model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateTierContract, Fix: "add\n- {cmd: " + plain + ", timeout: 5m}"}}}
	}
	got := coreapi.PresetLines(in(), table, map[string]plugin.Tool{"golangci-lint": {
		Setting: &plugin.Setting{Argv: &plugin.SettingArgv{File: ".golangci.yml", Argv: []string{"run", "--config", "{file}"}}},
		Wiring:  &plugin.Wiring{RunLine: &line},
	}})
	if want := placed + " --allow-parallel-runners ./..."; !strings.Contains(got.Findings[0].Fix, want) {
		t.Errorf("fix = %q, want %q", got.Findings[0].Fix, want)
	}
	if got := coreapi.PresetLines(in(), table, nil); !strings.Contains(got.Findings[0].Fix, plain) {
		t.Errorf("with no plugin: %q", got.Findings[0].Fix)
	}
	// a run line of a plugin with no setting is not the row's
	vet := "go vet -vettool x ./..."
	fix := model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateTierContract, Fix: "- {cmd: go vet ./..., timeout: 5m}"}}}
	if got := coreapi.PresetLines(fix, table, map[string]plugin.Tool{"go": {Wiring: &plugin.Wiring{RunLine: &vet}}}); got.Findings[0].Fix != "- {cmd: go vet ./..., timeout: 5m}" {
		t.Errorf("a row of a plugin with no setting changed: %q", got.Findings[0].Fix)
	}
}

// tierFindings is each tier finding in repo as its sentence and its fix.
func tierFindings(t *testing.T, repo fstest.MapFS) []string {
	t.Helper()
	w := embedded(t)
	var out []string
	for _, f := range coreapi.TierFindings(repo, coreapi.LoadReaders(w.Ports().Assets), coreapi.LoadTiers(w.Ports().Assets), "2026-11-15") {
		out = append(out, f.Msg+" Fix: "+f.Fix)
	}
	return out
}
