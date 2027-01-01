package tool_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit/fake"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestWithTheBlockSetNoStepStartsBelowTheSandboxedLevel: a caller that binds
// the isolated floor and prepares an isolated folder, as one that did not ask
// the sandbox's floor would, gets "not ready" naming the setting, and the tool
// is not started. Risk: a path of gragas that runs a tool outside the block.
func TestWithTheBlockSetNoStepStartsBelowTheSandboxedLevel(t *testing.T) {
	t.Parallel()
	root, mark := private(t), private(t)+"/ran"
	prog := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark)))
	cfg := blocked(t, root, prog)
	tl := tool.New(cfg)
	versionIn(t, tl, tool.HeldArmed)
	s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelIsolated, Note: (&notes{}).note,
		Scratch: model.Scratch{Dir: private(t), Level: model.Isolated, Seconds: 60}}
	_, err := stepRunOf(t, bind(t, tl, s))
	if !errors.Is(err, port.ErrStepNotReady) || !strings.Contains(fmt.Sprint(err), "sandbox set to none") {
		t.Errorf("a step at the isolated level with the block set: %v, want not ready naming the setting none", err)
	}
	if fileThere(mark) {
		t.Error("the tool was started for the step")
	}
}

// TestWithTheBlockSetAToolThatCannotBeHeldIsNotStarted: a tool whose folder
// holds the project or the home is "not run" with its reason and the way out,
// before it is asked its version, and one that lies in the project is passed
// over by the find with its reason. Neither is started. Risk: a tool that
// cannot be held runs without the block instead.
func TestWithTheBlockSetAToolThatCannotBeHeldIsNotStarted(t *testing.T) {
	t.Parallel()
	for claim, row := range map[string]struct {
		at     func(folder string) (root, home, prog string)
		reason string
		want   error
	}{
		"lies in the project": {func(f string) (string, string, string) { return f, f + "-home", f + "/bin/lint-a" },
			"at or below the root", port.ErrStepNotReady},
		"has a folder with the project": {func(f string) (string, string, string) { return f + "/proj", f + "-home", f + "/lint-a" },
			"holds the project root", port.ErrRefused},
		"has a folder with the home": {func(f string) (string, string, string) { return f + "-proj", f + "/me", f + "/lint-a" },
			"holds the account's home", port.ErrRefused},
	} {
		folder, mark := private(t)+"/w", private(t)+"/ran"
		root, home, prog := row.at(folder)
		for _, d := range []string{root, home, filepath.ToSlash(filepath.Dir(prog))} {
			if err := os.MkdirAll(filepath.FromSlash(d), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		prog = program(t, prog, answering(fake.AppendArgs(mark)))
		cfg := blocked(t, root, prog)
		cfg.AccountHome = filepath.FromSlash(home)
		tl := tool.New(cfg)
		s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
			Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
		_, err := tl.Bind(t.Context(), s)
		said := fmt.Sprint(err)
		if refused, ok := errors.AsType[*tool.Refused](err); ok {
			said += " " + strings.Join(refused.Refusal.Steps(), " ")
			if !strings.Contains(said, "sandbox set to none") {
				t.Errorf("a tool that %s: %q, want the way out named", claim, said)
			}
		}
		if !errors.Is(err, row.want) || !strings.Contains(said, row.reason) || fileThere(mark) {
			t.Errorf("a tool that %s: %v, started %v; want not run for %q, nothing started", claim, err, fileThere(mark), row.reason)
		}
	}
}
