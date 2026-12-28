package coreapi_test

import (
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestAProjectThatWritesWhatTheFirstFindingSaysHasNoTierFinding: the finding of
// a Taskfile that is not there prints one; written as printed, with the hook and
// the CI job its comments ask for, the tier contract finds nothing.
//
// Risk: a user meets the contract in rounds, one word at a time.
func TestAProjectThatWritesWhatTheFirstFindingSaysHasNoTierFinding(t *testing.T) {
	t.Parallel()
	for name, systems := range map[string]string{"no system declared": "", "two systems": "linux/amd64 darwin/arm64"} {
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
			repo["hooks/pre-push"] = &fstest.MapFile{Data: []byte("#!/bin/sh\nexec task pre-push\n")}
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
		"- {cmd: gotestsum -- ./... | tee test.log, set: [pipefail], timeout: 10m}",
		`- grep -q "DONE 0 tests" test.log && exit 1 || true`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("it does not say %q:\n%s", want, got)
		}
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
