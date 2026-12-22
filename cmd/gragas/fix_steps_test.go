package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	shell "github.com/birdtable/go-console/shell"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"

	"github.com/birdtable/gragas/internal/host/term"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFixIsRunAsItIsPrintedLineByLine: a refusal's fix, taken off the screen
// as a person copies it and run one line at a time, makes the walk that
// refused pass, in the plain look and in the accessible one. Each row opens
// this account's own files to others, so every step is one this account may
// run. The walk's own fix of one file is one step or two, as the system has
// it; the second row puts the steps of two such refusals into one, so the fix
// has two steps or more on every system. Each line is read back by
// shell.Split, which takes only a line shell.Quote wrote: two steps on one
// line, or a mark between them, fail here. Risk: a fix printed in a shape
// nobody can paste. Planted: the steps joined into one before they are drawn.
func TestAFixIsRunAsItIsPrintedLineByLine(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name  string
		files []string
		least int
	}{
		{"the walk's own fix of one file", []string{"one file.txt"}, 1},
		{"the fixes of two files in one refusal", []string{"one file.txt", "another.txt"}, 2},
	}
	looks := map[string]term.Look{"plain": {}, "accessible": {Rich: true, Accessible: true}}
	for _, row := range rows {
		for look, l := range looks {
			t.Run(row.name+", "+look, func(t *testing.T) {
				t.Parallel()
				dir := filestest.Private(t)
				var paths, steps []string
				for _, name := range row.files {
					p := filepath.Join(dir, name)
					filestest.WriteFile(t, p, []byte("x\n"))
					trusttest.Loosen(t, p, trusttest.OthersWrite)
					u, ok := errors.AsType[*hosttrust.Unsafe](walked(p))
					if !ok || len(u.Fix) == 0 {
						t.Fatalf("the walk of %s, which others can write: %+v; want it refused with a fix", p, u)
					}
					paths, steps = append(paths, p), append(steps, u.Fix...)
				}
				ref, err := model.NewRefusal(model.Refused, "others can write what is named here", nil, steps...)
				if err != nil {
					t.Fatal(err)
				}
				lines := typed(t, l.Closing(term.Ending{Word: ref.Word(), What: ref.Observed(), Next: ref.Steps()}))
				if len(lines) != len(steps) || len(lines) < row.least {
					t.Fatalf("%d lines to type, %q; want one for each of the %d steps", len(lines), lines, len(steps))
				}
				for _, line := range lines {
					runLine(t, line)
				}
				for _, p := range paths {
					if err := walked(p); err != nil {
						t.Errorf("after the printed lines were run, the walk of %s = %v; want it passed", p, err)
					}
				}
			})
		}
	}
}

// walked is what the walk every adapter asks says of the file p.
func walked(p string) error {
	_, err := hosttrust.Walk(hosttrust.Subject{Name: "the file", File: "the file", Last: hosttrust.File, Point: "name it there"}, p, hosttrust.Who{})
	return err
}

// typed is the lines under the closing word of what was printed, each as a
// person copies it, with the indent left behind.
func typed(t *testing.T, printed string) []string {
	t.Helper()
	_, under, ok := strings.Cut(printed, "others can write what is named here\n")
	if !ok {
		t.Fatalf("%q does not hold the sentence of the refusal", printed)
	}
	var out []string
	for line := range strings.Lines(under) {
		out = append(out, strings.TrimSpace(line))
	}
	return out
}

// runLine gives line, as it was printed, to a shell it was quoted for, on the
// shell's standard input as a person pastes it. It is first read back as one
// command of the two that open or close a file of this account's, and never
// sudo.
func runLine(t *testing.T, line string) {
	t.Helper()
	d := shell.POSIX
	if strings.HasPrefix(line, "icacls ") {
		d = shell.Windows
	}
	argv, err := shell.Split(d, line)
	if err != nil || len(argv) == 0 {
		t.Fatalf("the printed line %q is no one command: %v", line, err)
	}
	var c *exec.Cmd
	switch argv[0] {
	case "chmod":
		c = exec.CommandContext(t.Context(), "sh")
	case "icacls":
		c = exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "-")
	default:
		t.Fatalf("the printed line %q starts %s; want chmod or icacls, which this account may run on its own file", line, argv[0])
	}
	c.Stdin = strings.NewReader(line + "\n")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("the printed line %q: %v: %s", line, err, out)
	}
}
