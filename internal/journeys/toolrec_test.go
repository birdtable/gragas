package journeys

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
)

// toolrecAt installs the record and replay wrapper as name in a folder of
// its own, its settings beside it, and hands back the program.
func toolrecAt(t *testing.T, name, settings string) string {
	t.Helper()
	tools, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build("./internal/journeys/testdata/toolrec").Install(t, tools, name)
	if err := os.WriteFile(strings.TrimSuffix(program, filepath.Ext(program))+".toolrec", []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return program
}

// toolrecRun runs program with args in dir and hands back what it gave.
func toolrecRun(t *testing.T, program, dir string, args ...string) result {
	t.Helper()
	var out, errb strings.Builder
	c := exec.CommandContext(t.Context(), program, args...) //nolint:gosec // the wrapper this test installed
	c.Dir, c.Stdout, c.Stderr = dir, &out, &errb
	err := c.Run()
	code := 0
	if x, ok := errors.AsType[*exec.ExitError](err); ok {
		code = x.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{stdout: out.String(), stderr: errb.String(), code: code}
}

// TestToolrecReplaysWhatItRecordedAndSaysWhyAMissMissed: the wrapper the
// fixture journey replays the real tool through, recording the stand-in
// enforcer in one folder and replaying it in another with the same file:
// the replay gives the same output and exit with the folder as the replay's
// own, and runs nothing; a folder whose file differs misses, exits 97 and
// names the file. Risk: a replay keyed by this machine's paths, so it never
// hits elsewhere, or one that hits on another folder's files.
func TestToolrecReplaysWhatItRecordedAndSaysWhyAMissMissed(t *testing.T) {
	t.Parallel()
	real := testenv.Build("./internal/host/tool/testdata/standin/prog").Path()
	recordings, notes := t.TempDir(), t.TempDir()
	runs, misses := filepath.Join(notes, "runs"), filepath.Join(notes, "misses")
	rec := toolrecAt(t, "standin", "mode record\nreal "+real+"\ndir "+recordings+"\nruns "+runs+"\n")
	rep := toolrecAt(t, "standin", "mode replay\ndir "+recordings+"\nmisses "+misses+"\n")
	folder := func(body string) string {
		dir, err := confine.Resolve(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	first, second := folder("ok\nBAD\n"), folder("ok\nBAD\n")
	want := toolrecRun(t, rec, first, "check", filepath.Join(first, "x.txt"))
	if want.code != 1 || !strings.Contains(want.stdout, filepath.Join(first, "x.txt")+":2:no-bad") {
		t.Fatalf("recording the stand-in: exit %d\n%s%s", want.code, want.stdout, want.stderr)
	}
	got := toolrecRun(t, rep, second, "check", filepath.Join(second, "x.txt"))
	if got.code != 1 || got.stdout != strings.ReplaceAll(want.stdout, first, filepath.ToSlash(second)) {
		t.Errorf("the replay: exit %d\n%s%s\nthe recording: exit %d\n%s", got.code, got.stdout, got.stderr, want.code, want.stdout)
	}
	if b, _ := os.ReadFile(runs); strings.Count(string(b), "\n") != 1 {
		t.Errorf("the record wrapper logged %q, want one run", b)
	}
	other := folder("ok\nfine\n")
	miss := toolrecRun(t, rep, other, "check", filepath.Join(other, "x.txt"))
	b, _ := os.ReadFile(misses)
	if miss.code != 97 || !strings.Contains(string(b), "x.txt: other bytes") {
		t.Errorf("a folder with another file: exit %d, want 97; the misses file says\n%s", miss.code, b)
	}
}
