package tool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAClaimsCommandRunsBehindTheBlockOrNotAtAll: the command of a claim is
// held to its scratch folder and Home, reads its program's folder and nothing
// of the project, and where it cannot be held so it does not start: no other
// level, no deadline, no block, no program beside the project. No refusal
// offers the isolated level or the setting none, neither of which a claim has.
// Where a script is no program (noScripts) no interpreter's folder is read:
// the held child can't start the file, and nothing runs.
// Planted: the level not asked for; the deadline not asked for; the start
// check not asked; the isolated fallback left in the words (each row red).
func TestAClaimsCommandRunsBehindTheBlockOrNotAtAll(t *testing.T) {
	t.Parallel()
	type made struct {
		c      model.TryCommand
		config tool.Config
		mark   string
	}
	unnamed, option := "first line names its interpreter, with no option", "name a program that needs no other folder"
	if noScripts() {
		// the refusal of a file not started says nothing of a first line
		unnamed = option
	}
	for name, row := range map[string]struct {
		spoil func(*testing.T, *made)
		want  error
		says  string
		// and is a second thing the refusal says
		and string
		// interpreter marks a row about the folder of a script's interpreter
		interpreter bool
	}{
		"held":          {spoil: func(*testing.T, *made) {}},
		"another level": {spoil: func(_ *testing.T, m *made) { m.c.Scratch.Level = model.Isolated }, want: port.ErrRefused, says: "sandboxed or not at all"},
		"no deadline":   {spoil: func(_ *testing.T, m *made) { m.c.Scratch.Seconds = 0 }, want: port.ErrRefused, says: "sandboxed or not at all"},
		"no start check": {spoil: func(_ *testing.T, m *made) {
			m.config.BlockWorks = func(context.Context) error { return fmt.Errorf("denied: %w", port.ErrUnavailable) }
		}, want: port.ErrUnavailable, says: "as the command of a claim always is"},
		"no block": {spoil: func(t *testing.T, m *made) { t.Helper(); setMode(t, m.c.Scratch.Dir, "no block") }, want: port.ErrUnavailable, says: "as the command of a claim always is"},
		"a script the block did not start": {spoil: func(t *testing.T, m *made) {
			t.Helper()
			scripted(t, m.c.Program)
			setMode(t, m.c.Scratch.Dir, "not started")
		}, want: port.ErrRefused, says: unnamed, and: option},
		"a program folder that holds the project": {spoil: func(t *testing.T, m *made) {
			t.Helper()
			m.c.Root = model.Root(filepath.ToSlash(filepath.Dir(filepath.FromSlash(m.c.Program))) + "/proj")
			if err := os.Mkdir(filepath.FromSlash(string(m.c.Root)), 0o700); err != nil {
				t.Fatal(err)
			}
		}, want: port.ErrRefused},
		"an interpreter's folder that holds the project": {spoil: func(t *testing.T, m *made) {
			t.Helper()
			at := scripted(t, m.c.Program)
			m.c.Root = model.Root(filepath.ToSlash(at) + "/proj")
			if err := os.Mkdir(filepath.Join(at, "proj"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, want: port.ErrRefused, says: "holds the project root", interpreter: true},
		"an interpreter's folder that holds the home": {spoil: func(t *testing.T, m *made) {
			t.Helper()
			at := scripted(t, m.c.Program)
			m.config.AccountHome = filepath.Join(at, "home")
			if err := os.Mkdir(m.config.AccountHome, 0o700); err != nil {
				t.Fatal(err)
			}
		}, want: port.ErrRefused, says: "holds the account's home", interpreter: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := made{mark: private(t) + "/ran"}
			prog := program(t, private(t)+"/lint-a", []fake.Step{fake.AppendArgs(m.mark), fake.Out("tool ran\n")})
			m.config = blocked(t, private(t), prog)
			m.c = model.TryCommand{Root: model.Root(private(t)), Name: "lint-a", Program: prog, Args: []string{"x"},
				Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
			row.spoil(t, &m)
			out, err := tool.New(m.config).TryCommand(t.Context(), m.c)
			if row.interpreter && noScripts() {
				scriptNotStarted(t, out, err, m.mark)
				return
			}
			if row.want != nil {
				said := fmt.Sprint(err)
				if hint, ok := errors.AsType[interface {
					error
					Hint() string
				}](err); ok {
					said += " " + hint.Hint()
				}
				if !errors.Is(err, row.want) || !strings.Contains(said, row.says) || !strings.Contains(said, row.and) ||
					strings.Contains(said, "isolated level") || strings.Contains(said, "sandbox set to none") || strings.Contains(said, "plugin") || strings.Contains(said, "grant names") || fileThere(m.mark) {
					t.Errorf("%+v, %q, ran %v; want %v saying %q and nothing run", out, said, fileThere(m.mark), row.want, row.says)
				}
				return
			}
			if err != nil || out.Code != exit.Done || !strings.Contains(string(out.Stdout), "tool ran") || !fileThere(m.mark) {
				t.Fatalf("a held command = %+v, %v", out, err)
			}
			b, err := os.ReadFile(filepath.Join(filepath.FromSlash(m.c.Scratch.Dir), fakeHeld))
			if err != nil {
				t.Fatal(err)
			}
			var h exit.Held
			if err := json.Unmarshal(b, &h); err != nil {
				t.Fatal(err)
			}
			root := filepath.FromSlash(string(m.c.Root))
			under := func(p string) bool { rel, err := filepath.Rel(root, p); return err == nil && filepath.IsLocal(rel) }
			if h.ReadWrite[0] != filepath.FromSlash(m.c.Scratch.Dir) || len(h.ReadWrite) != 2 ||
				!slices.Contains(h.ReadOnly, filepath.Dir(filepath.FromSlash(prog))) || slices.ContainsFunc(slices.Concat(h.ReadWrite, h.ReadOnly), under) {
				t.Errorf("held to %q and %q", h.ReadWrite, h.ReadOnly)
			}
		})
	}
}

// scriptNotStarted holds a run to a file the system could not start: no error of
// gragas's, a code that is not done, the held child saying why, and no mark.
func scriptNotStarted(t *testing.T, out model.Output, err error, mark string) {
	t.Helper()
	if err != nil || out.Code == exit.Done || !strings.Contains(string(out.Stderr), "was not started") || fileThere(mark) {
		t.Errorf("a script where none is a program = %+v, %v, ran %v; want it not started", out, err, fileThere(mark))
	}
}

// scripted writes the program at prog as a script, its interpreter alone in a
// new folder, and answers that folder.
func scripted(t *testing.T, prog string) string {
	t.Helper()
	at := private(t)
	interp := filepath.Join(at, "interp")
	for p, text := range map[string]string{interp: "not run", filepath.FromSlash(prog): "#!" + interp + "\n"} {
		if err := os.WriteFile(p, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return at
}
