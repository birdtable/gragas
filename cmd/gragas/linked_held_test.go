package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestALinkedWorkspaceFolderCannotBeReadOrWrittenBehindTheBlock: a sandboxed
// step whose dependencies are a workspace's node_modules, one of them a link
// to the project's own folder beside it, reads the dependencies and is refused
// the folder behind that link, and writes neither, behind the real block.
// Each refusal is said by the script in a word of its own. The subtest's name
// says which was shown: where the machine gives no block, only that the block
// is refused as not there.
//
// Risk: verify's run over a project's dependencies reaching its source.
func TestALinkedWorkspaceFolderCannotBeReadOrWrittenBehindTheBlock(t *testing.T) {
	t.Parallel()
	if none := blockHere(t); none != nil {
		t.Run("no block here", func(t *testing.T) {
			t.Parallel()
			if !errors.Is(none, port.ErrUnavailable) {
				t.Errorf("with no block here: %v; want port.ErrUnavailable", none)
			}
		})
		return
	}
	t.Run("behind the block", func(t *testing.T) {
		t.Parallel()
		linkedBehindTheBlock(t)
	})
}

// linkedBehindTheBlock is the sandboxed step over the linked folder, on a
// machine that gives the block.
func linkedBehindTheBlock(t *testing.T) {
	t.Helper()
	project, err := filepath.EvalSymlinks(filestest.Private(t))
	if err != nil {
		t.Fatal(err)
	}
	deps := filepath.Join(project, "node_modules")
	own := filepath.Join(deps, "own", "own.js")
	beside := filepath.Join(project, "beside", "beside.js")
	for p, data := range map[string]string{own: "own-text\n", beside: "beside-text\n"} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(data))
	}
	testenv.Link(t, filepath.Dir(beside), filepath.Join(deps, "beside"))
	// a link that led nowhere would read as refused below
	if got, err := os.ReadFile(filepath.Join(deps, "beside", "beside.js")); err != nil || string(got) != "beside-text\n" {
		t.Fatalf("through the link the test reads %q, %v; want beside-text", got, err)
	}

	// the block starts no #! script, so the program is the shell and the script
	// is what it is told to run; it is in testdata, as text of one system is
	script, err := os.ReadFile(filepath.Join("testdata", "linked-held.sh"))
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	if sh, err = filepath.EvalSymlinks(sh); err != nil {
		t.Fatal(err)
	}

	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.ToSlash(project)
	cfg := config.Config{CacheDir: filestest.Private(t), ChildPath: filepath.Dir(cat), Settings: config.Settings{Sandbox: netblock,
		ToolPaths: map[string]map[string]string{root: {"lint-a@1.0.0": filepath.ToSlash(sh)}}}}
	box := sandboxFor(cfg, nil)
	sc, err := box.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed,
		Resolve: model.Link{Path: "node_modules", Dir: filepath.ToSlash(deps)}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := box.Release(sc); err != nil {
			t.Error(err)
		}
	})
	sc.Seconds = 60
	grant := plugin.Tool{Tool: "lint-a", Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0 <2.0.0",
		VersionArgv: []string{"-c", string(script), "sh", "--version"}}}}}
	bound, err := tools(cfg, 0, nil, box, nil).Bind(t.Context(), plugin.Scope{Manifest: grant, Root: model.Root(root), Floor: plugin.LevelSandboxed,
		Note: func(context.Context, plugin.Noted) error { return nil }, Scratch: sc})
	if err != nil {
		t.Fatal(err)
	}
	res, err := bound.Run(t.Context(), 1, 1, plugin.Step{Run: &plugin.Run{Program: "lint-a", Argv: []string{"-c", string(script)}}})
	if err != nil {
		t.Fatal(err)
	}
	said := func(b *plugin.Bytes) string {
		if b == nil || b.Text == nil {
			return ""
		}
		return *b.Text
	}
	out := said(res.Stdout)
	if !strings.Contains(out, "own-text") || !strings.Contains(out, "done") {
		t.Fatalf("the step did not read the file in node_modules: stdout %q, stderr %q", out, said(res.Stderr))
	}
	if strings.Contains(out, "beside-text") {
		t.Errorf("the read through the link to the project's folder was not refused: %q", out)
	}
	for _, word := range []string{"read-refused-beside", "write-refused-beside", "write-refused-own"} {
		if !strings.Contains(out, word) {
			t.Errorf("the step did not say %s: stdout %q, stderr %q", word, out, said(res.Stderr))
		}
	}
	for p, want := range map[string]string{own: "own-text\n", beside: "beside-text\n"} {
		if got, err := os.ReadFile(p); err != nil || string(got) != want {
			t.Errorf("after the step %s holds %q, %v; want %q as it was", p, got, err, want)
		}
	}
}
