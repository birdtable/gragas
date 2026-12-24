package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// printedHookLine is the pre-commit query line as init prints it, read from
// init's golden: its two halves' words, which hold no quote.
func printedHookLine(t *testing.T) (names, query []string) {
	t.Helper()
	golden, err := os.ReadFile(filepath.FromSlash("../../internal/cli/root/testdata/init-wiring.golden"))
	if err != nil {
		t.Fatal(err)
	}
	for row := range strings.SplitSeq(string(golden), "\n") {
		line, ok := strings.CutPrefix(row, "  hook pre-commit  git ")
		if !ok || strings.ContainsAny(line, `"'`) {
			continue
		}
		git, gragas, ok := strings.Cut(line, " | gragas ")
		if ok {
			return strings.Fields(git), strings.Fields(gragas)
		}
	}
	t.Fatal("init's golden holds no line of git piped to gragas")
	return nil, nil
}

// TestTheHookLineInitPrintsAnswersForTheStagedFiles: the printed line, run at
// the repository's root, gives the rules of the files the commit holds in
// their groups and ends 0, a deleted file aside; over the size guard it prints
// the cut answer with its next command and ends 0. Risk: a person pastes a
// line that stops their commit, or says nothing.
func TestTheHookLineInitPrintsAnswersForTheStagedFiles(t *testing.T) {
	t.Parallel()
	gitArgs, queryArgs := printedHookLine(t)
	dir, cfg, _ := queryProjectOver(t)
	writeFiles(t, dir, map[string]string{"a/main.go": "package main\n\n// more\n", "c/serve.go": "package c\n\n// more\n"})
	for _, args := range [][]string{{"add", "a/main.go", "c/serve.go"}, {"rm", "-q", "b/lib.go"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	staged := configtest.MustGit(t, dir, nil, gitArgs...)
	if string(staged) != "a/main.go\nc/serve.go\n" {
		t.Fatalf("the first half names %q", staged)
	}
	hook := func() (int, string) {
		t.Helper()
		store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		return ranReading(t.Context(), t, cfg, dir, runStores{plain: store, in: bytes.NewReader(staged)}, queryArgs...)
	}
	code, said := hook()
	for _, want := range []string{"command-or-library", "go.a.1", "go.a.2", "go.a.3"} {
		if code != 0 || !strings.Contains(said, want) {
			t.Errorf("exit %d, want 0 and %q said\n%s", code, want, said)
		}
	}
	writeFiles(t, dir, map[string]string{".gragas/settings.json": `{"size_guard_tokens":1}` + "\n"})
	code, said = hook()
	for _, want := range []string{"rows 1 to 1 of ", "--offset 1"} {
		if code != 0 || !strings.Contains(said, want) {
			t.Errorf("over the guard: exit %d, want 0 and %q said\n%s", code, want, said)
		}
	}
}

// TestAHookOfThePrintedLinesEndsAsCheckDoes: the pre-commit lines init prints,
// run in the printed order as a hook without set -e, end with check's code
// where check fails on a finding. Risk: the query line, which ends 0, stands
// last and a commit check refuses goes through.
func TestAHookOfThePrintedLinesEndsAsCheckDoes(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile(filepath.FromSlash("../../internal/cli/root/testdata/init-wiring.golden"))
	if err != nil {
		t.Fatal(err)
	}
	gitArgs, queryArgs := printedHookLine(t)
	dir, cfg, run := queryProjectOver(t)
	// the CI file holds no line of check, a finding check fails on
	writeFiles(t, dir, map[string]string{"a/main.go": "package main\n\n// more\n", ".github/workflows/ci.yml": "jobs: {}\n"})
	configtest.MustGit(t, dir, nil, "add", "a/main.go")
	staged := configtest.MustGit(t, dir, nil, gitArgs...)
	checkCode, hookCode, last := 0, 0, ""
	for row := range strings.SplitSeq(string(golden), "\n") {
		line, ok := strings.CutPrefix(row, "  hook pre-commit  ")
		if !ok {
			continue
		}
		if line == "gragas check" {
			checkCode, last = run(".", "check")
			hookCode = checkCode
			continue
		}
		store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		hookCode, last = ranReading(t.Context(), t, cfg, dir, runStores{plain: store, in: bytes.NewReader(staged)}, queryArgs...)
	}
	if checkCode == 0 || hookCode != checkCode {
		t.Errorf("check ended %d and the hook %d, want the same and not 0\n%s", checkCode, hookCode, last)
	}
}
