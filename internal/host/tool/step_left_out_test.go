package tool_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-testkit/fake"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// leftOutPath is a PATH of a folder others can write, a relative folder, a
// folder in the project at root and a kept one, with the first and the third.
func leftOutPath(t *testing.T, root model.Root) (open, inside, pathEnv string) {
	t.Helper()
	inside = filepath.Join(filepath.FromSlash(string(root)), "held")
	open = filepath.Join(filepath.FromSlash(private(t)), "open")
	for _, dir := range []string{inside, open} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	trusttest.Loosen(t, open, trusttest.OthersWrite)
	return open, inside, pathList(open, "rela\ntive", inside, pathFolder())
}

// TestAStepRunnerAnswersTheFoldersItsRunWasGivenWithout: after a run, each
// folder left out for trust or form is answered with why, in PATH order; one
// in the project and the kept one are not. Before a run, and under OwnPlace,
// which leaves nothing out, there is none.
func TestAStepRunnerAnswersTheFoldersItsRunWasGivenWithout(t *testing.T) {
	t.Parallel()
	for _, ownPlace := range []bool{false, true} {
		s, _, prog := steps(t, model.Isolated, plugin.LevelIsolated, &notes{}, fake.PrintEnv("PATH"), fake.Exit(3))
		open, inside, pathEnv := leftOutPath(t, s.Root)
		tl := tool.New(tool.Config{Paths: map[string]map[string]string{string(s.Root): {"lint-a@1.2.3": prog}}, Path: pathEnv, Lang: "C", VersionWait: versionWait})
		s.OwnPlace = ownPlace
		r := bind(t, tl, s)
		if got := r.LeftOut(); got != "" {
			t.Errorf("before a run, own place %v: %q", ownPlace, got)
		}
		res, err := r.Run(t.Context(), 1, 1, runOf())
		if err != nil {
			t.Fatal(err)
		}
		// the folder stays left out: only OwnPlace's run is given it
		if given := filepath.SplitList(strings.TrimSpace(text(t, res.Stdout))); slices.Contains(given, open) != ownPlace || !slices.Contains(given, pathFolder()) {
			t.Errorf("own place %v: the run's PATH is %q", ownPlace, given)
		}
		got := r.LeftOut()
		side := bind(t, tl, s)
		ready, _, err := side.Ready(t.Context(), 1, []plugin.Step{runOf(), runOf()})
		if err != nil || ready == nil {
			t.Fatalf("Ready = %v, %v", ready, err)
		}
		errs := make([]error, 2)
		for i := range errs {
			_, errs[i] = ready.Start(t.Context(), i)
		}
		if _, err := ready.End(errs); err != nil {
			t.Fatal(err)
		}
		if together := side.LeftOut(); together != got {
			t.Errorf("side by side left out %q, one at a time %q", together, got)
		}
		if ownPlace {
			if got != "" {
				t.Errorf("under OwnPlace: %q, want none", got)
			}
			continue
		}
		// each folder's own text, in PATH order, each after "; "
		parts := strings.Split(strings.TrimPrefix(got, "; "), "; the folder ")
		if !strings.HasPrefix(got, "; the folder ") || len(parts) != 2 {
			t.Fatalf("left out %q, want the folder others write and the relative one", got)
		}
		for i, want := range [][]string{{filepath.Base(open), "not trusted", "is left out"}, {`'rela\ntive'`, "is relative", "is left out"}} {
			for _, w := range want {
				if !strings.Contains(parts[i], w) {
					t.Errorf("%q lacks %q", parts[i], w)
				}
			}
		}
		if strings.Contains(got, filepath.Base(inside)+"' of the PATH") || strings.Contains(got, "put ") || strings.Contains(got, "\n") {
			t.Errorf("%q names the project's folder or gives advice", got)
		}
	}
}

// TestAVersionAskThatFailsNamesTheFoldersLeftOut: the ask is a run too.
func TestAVersionAskThatFailsNamesTheFoldersLeftOut(t *testing.T) {
	t.Parallel()
	s, _, _ := steps(t, model.Isolated, plugin.LevelIsolated, &notes{})
	open, _, pathEnv := leftOutPath(t, s.Root)
	prog := program(t, private(t)+"/lint-a", printing("", 3))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{string(s.Root): {"lint-a@1.2.3": prog}}, Path: pathEnv, Lang: "C", VersionWait: versionWait})
	_, err := tl.Bind(t.Context(), s)
	if err == nil {
		t.Fatal("a tool that exits 3 when asked its version was bound")
	}
	for _, want := range []string{"exits 3", filepath.Base(open), "is left out"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q lacks %q", err, want)
		}
	}
}
