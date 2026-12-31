package journeys

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"
)

// A step's read-write folders are the scratch folder it runs in, its Home and
// the caches kept for it, each made by gragas and removed by it from outside
// the block. A program may do what it likes beneath one, and nothing to the
// folder itself: go-proc's block grants what is beneath a read-write folder.

// ranAs starts the held child with argv in dir and env, the code file made
// empty first, and answers what the code file says and the run.
func (h held) ranAs(t *testing.T, dir string, env map[string]string, argv []string) (string, result) {
	t.Helper()
	if err := os.WriteFile(h.code, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := run(t, dir, env, argv...)
	said, err := os.ReadFile(h.code)
	if err != nil {
		t.Fatal(err)
	}
	return string(said), r
}

// TestAStepEmptiesItsGrantedFolderAndCannotTakeItAway: behind gragas's held
// child a program that cleans up after itself empties its read-write folder,
// and is denied moving that folder, removing it and so making it again, where
// the same program with no block does all four. gragas keeps the folder by its
// name to read the step's files from and to remove it, so none of its own
// steps asks for more. On a system that has no block (sandbox.ErrNoSystem),
// the code file says so and the folder keeps its file. A host that sets no
// block where its system has one is red with the error, by intent.
//
// What it costs when this fails: a tool that can't clean up after itself, or a
// folder gone when gragas reads the step's files.
func TestAStepEmptiesItsGrantedFolderAndCannotTakeItAway(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	fill := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fill(h.rw)
	gone := map[string]string{"GONE": h.rw}
	if _, err := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{h.ro}}, h.writer); err != nil {
		if !errors.Is(err, sandbox.ErrNoSystem) {
			t.Fatalf("sandbox.Check: %v, want a block, or a system that has none", err)
		}
		if said, r := h.ranAs(t, h.ro, gone, h.argv()); said != heldNoBlock || r.code != 1 || !there(filepath.Join(h.rw, "sub", "f")) {
			t.Errorf("with no block here (%v), the code file says %q, exit %d (%s); want %q, exit 1 and the file left", err, said, r.code, r.stderr, heldNoBlock)
		}
		return
	}
	said, r := h.ranAs(t, h.ro, gone, h.argv())
	if want := "empty=done move=denied remove=denied make=denied\n"; said != heldArmed || r.code != 0 || r.stdout != want {
		t.Errorf("blocked: the code file says %q, exit %d, %q (%s); want %q, exit 0 and %q", said, r.code, r.stdout, r.stderr, heldArmed, want)
	}
	if entries, err := os.ReadDir(h.rw); err != nil || len(entries) != 0 {
		t.Errorf("the granted folder holds %v, %v; want it there and empty", entries, err)
	}
	open := filepath.Join(noLink(t, testenv.TempDir(t)), "open")
	fill(open)
	c := commandOf(t, h.writer, h.ro, map[string]string{"GONE": open})
	c.Stdout = nil
	out, err := c.Output()
	if want := "empty=done move=done remove=done make=done\n"; err != nil || string(out) != want {
		t.Errorf("the open control: %q, %v; want %q", out, err, want)
	}
}

// TestAReadOnlyFolderBeneathAReadWriteOneIsNotRun: the held child given a
// read-only folder beneath its read-write one says the tool did not run, in
// one line that names the folder, and the program never starts. The one pair of
// a step's grants found that can meet so is a program an earlier step installed beneath a
// cache kept for its grant, where a setting or the PATH then names that
// program: its folder is read-only, the kept cache above it read-write. The
// step is refused, never run with the wider grant or with no block. A system
// that has no block (sandbox.ErrNoSystem) refuses the run whichever folders it
// names. A host that sets no block where its system has one is red with the
// error, by intent.
//
// What it costs when this fails: a step run with other grants than its record
// says.
func TestAReadOnlyFolderBeneathAReadWriteOneIsNotRun(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	bin := filepath.Join(h.rw, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	prog, out := writer(t, bin), filepath.Join(h.rw, "out")
	said, r := h.ranAs(t, h.rw, map[string]string{"OUT": out}, h.argvOf(bin, prog))
	if there(filepath.Join(out, "f")) || r.code != 1 || !strings.HasPrefix(r.stderr, "gragas "+heldWord+": ") {
		t.Errorf("exit %d (%s), written %v; want exit 1, the child's line and nothing written", r.code, r.stderr, there(filepath.Join(out, "f")))
	}
	if _, err := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{h.ro}}, h.writer); errors.Is(err, sandbox.ErrNoSystem) {
		return
	} else if err != nil {
		t.Fatalf("sandbox.Check: %v, want a block, or a system that has none", err)
	}
	if said != heldNotStarted || !strings.Contains(r.stderr, filepath.Base(bin)) {
		t.Errorf("the code file says %q (%s); want %q and the folder %s named", said, r.stderr, heldNotStarted, bin)
	}
}
