package journeys

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The sandboxed level's block is go-proc's RunHolding, and go-proc's own
// suite proves it on each system, row by row: the network, files outside the
// folders, a write in a read-only one (go-proc's sandbox tests). The journey
// proves only that gragas's held child is that block: the
// built gragas, started with heldWord as host/tool starts it, runs a program
// that writes a file under the folder OUT names, and the write lands in a
// read-write folder and nowhere else, where the same program run with no
// block writes each. A host that gives no block answers it on the code file
// and the program never runs.

// heldWord is gragas's hidden held child, internal/exit's HeldWord: the
// journeys reach gragas only as its binary, so the word is written here as
// the binary takes it.
const heldWord = "held-run"

// The code file's answers, internal/exit's HeldArmed, HeldNoBlock and
// HeldNotStarted.
const (
	heldArmed      = "A"
	heldNoBlock    = "B"
	heldNotStarted = "S"
)

// held is one held run's folders: the code file, in a folder of its own
// apart from the grants, the read-write folder, the read-only one the
// program is in, and a folder outside both.
type held struct {
	code, temp, rw, ro, outside, writer string
	// tempNames is go-proc's temporary variables, which the held argv hands
	// the child as host/tool does.
	tempNames []string
}

func newHeldRun(t *testing.T) held {
	t.Helper()
	h := held{temp: shortTemp(t), rw: noLink(t, testenv.TempDir(t)), ro: noLink(t, testenv.TempDir(t)), outside: noLink(t, testenv.TempDir(t))}
	h.code = filepath.Join(h.temp, "code")
	h.writer = writer(t, h.ro)
	h.tempNames = slices.Collect(configtest.TempNames(t))
	return h
}

// argv is the held child's argv as host/tool writes it, the writer its tool.
func (h held) argv() []string { return h.argvOf(h.ro, h.writer) }

// argvOf is the held child's argv as host/tool writes it, with ro the
// read-only folder and tool the tool's path and its arguments.
func (h held) argvOf(ro string, tool ...string) []string {
	a := []string{heldWord, "code", h.code, "temp", h.temp}
	for _, n := range h.tempNames {
		a = append(a, "tempvar", n)
	}
	return append(append(a, "rw", h.rw, "ro", ro, "--"), tool...)
}

// shortTemp is the held child's temporary folder, made directly in the run's
// temporary folder and not in one named after the test: go-proc binds its probe's Unix sockets in a folder
// under it, and a socket's path has room for little more than a hundred
// bytes, which a test's own folder, named after the test, can use up.
func shortTemp(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return noLink(t, dir)
}

// writer puts the journey's writer program (testdata/writer) in dir: it
// writes the file f in the folder OUT names, exiting 9 when it cannot, and
// never asks for its own path, which a block that hides the folders above
// its own would refuse.
func writer(t *testing.T, dir string) string {
	t.Helper()
	b := testenv.Build("internal/journeys/testdata/writer")
	p := b.Path()
	if p == "" {
		t.Fatalf("the writer did not build:\n%s", configtest.GoSaid(b.Run().Stderr))
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	w := filepath.Join(dir, filepath.Base(p))
	if err := os.WriteFile(w, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

// run starts the held child with the program writing under out, the code
// file made empty first as the parent makes it, and answers what the code
// file says and the run.
func (h held) run(t *testing.T, out string) (string, result) {
	t.Helper()
	if err := os.WriteFile(h.code, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := run(t, h.rw, map[string]string{"OUT": out}, h.argv()...)
	b, err := os.ReadFile(h.code)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), r
}

// open runs the program with no block, writing under out: the control.
func (h held) open(t *testing.T, out string) int {
	t.Helper()
	c := commandOf(t, h.writer, h.rw, map[string]string{"OUT": out})
	if err := c.Run(); err != nil {
		if e, ok := errors.AsType[*exec.ExitError](err); ok {
			return e.ExitCode()
		}
		t.Fatalf("the writer with no block: %v", err)
	}
	return 0
}

// TestTheHeldChildHoldsTheProgramToItsFolders: behind gragas's held child a
// write in the read-write folder lands, and one outside every folder or in
// the read-only folder is refused (the program's exit 9, nothing written),
// where the same writes with no block land, so a refusal is the block's. The
// code file says armed for each, the program having run. Where the host
// gives no block, the code file says so, and nothing is written.
//
// What it costs when this fails: a step recorded as sandboxed that wrote
// outside its scratch folder.
func TestTheHeldChildHoldsTheProgramToItsFolders(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	if _, err := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{h.ro}}, h.writer); err != nil {
		if !errors.Is(err, sandbox.ErrNoBlock) {
			t.Fatalf("sandbox.Check: %v, want a block or ErrNoBlock", err)
		}
		said, r := h.run(t, filepath.Join(h.rw, "in"))
		if said != heldNoBlock || r.code != 1 || !strings.Contains(r.stderr, "gragas "+heldWord+": ") || there(filepath.Join(h.rw, "in", "f")) {
			t.Errorf("with no block here (%v), the code file says %q, exit %d, stderr %q; want %q, exit 1, the child's line, and nothing written", err, said, r.code, r.stderr, heldNoBlock)
		}
		return
	}
	said, r := h.run(t, filepath.Join(h.rw, "in"))
	if said != heldArmed || r.code != 0 || !there(filepath.Join(h.rw, "in", "f")) {
		t.Fatalf("a write in the read-write folder: the code file says %q, exit %d (%s); want %q, exit 0 and the file written", said, r.code, r.stderr, heldArmed)
	}
	for _, row := range []struct{ claim, out string }{
		{"a write outside every folder", h.outside},
		{"a write in the read-only folder", h.ro},
	} {
		said, r := h.run(t, row.out)
		if said != heldArmed || r.code != 9 || there(filepath.Join(row.out, "f")) {
			t.Errorf("%s, blocked: the code file says %q, exit %d (%s), written %v; want %q, exit 9, nothing written", row.claim, said, r.code, r.stderr, there(filepath.Join(row.out, "f")), heldArmed)
		}
		if code := h.open(t, row.out); code != 0 || !there(filepath.Join(row.out, "f")) {
			t.Errorf("%s, the open control: exit %d, written %v; want 0 and the file", row.claim, code, there(filepath.Join(row.out, "f")))
		}
		_ = os.Remove(filepath.Join(row.out, "f"))
	}
}

// probeWord is the start check's program, internal/exit's ProbeWord.
const probeWord = "held-probe"

// counting is a listener on this machine's loopback that takes every
// connection and notes where it came from, and its address.
func counting(t *testing.T) (addr string, from <-chan string) {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan string, 16)
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			seen <- c.RemoteAddr().String()
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	return ln.Addr().String(), seen
}

// reachedSince is how many connections the listener took before a mark the
// test dials itself: a loopback listener takes them in the order they came.
func reachedSince(t *testing.T, addr string, from <-chan string) int {
	t.Helper()
	var d net.Dialer
	c, err := d.DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	mark := c.LocalAddr().String()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	n := 0
	for {
		select {
		case f := <-from:
			if f == mark {
				return n
			}
			n++
		case <-time.After(10 * time.Second):
			t.Fatal("the listener did not take the test's own mark")
		}
	}
}

// TestTheHeldProbeIsDeniedTheListenerAndTheFileOutside: the built gragas as
// the start check's probe, with no block, reaches a loopback listener and a
// file outside every folder; the same probe behind gragas's held child, its
// own folder granted read-only, is denied both (EPERM or EACCES) and the
// listener takes nothing. This is the row that proves the
// block on a system whose go-proc block has no probe of its own, macOS's.
// Where the host gives no block, the code file says so and the probe
// never runs.
//
// What it costs when this fails: a step recorded as sandboxed on a machine
// whose block let the network or a file outside through.
func TestTheHeldProbeIsDeniedTheListenerAndTheFileOutside(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	bin := noLink(t, gragasBin(t))
	file := filepath.Join(h.outside, "secret")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr, from := counting(t)
	const nonce = "0123456789abcdef0123456789abcdef"
	if r := run(t, h.rw, nil, probeWord, nonce, addr, file); r.code != 0 || r.stdout != nonce+" dial=reached read=reached\n" || reachedSince(t, addr, from) != 1 {
		t.Fatalf("the probe with no block: exit %d, %q (%s); want exit 0, both reached and one connection", r.code, r.stdout, r.stderr)
	}
	if err := os.WriteFile(h.code, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := run(t, h.rw, nil, h.argvOf(filepath.Dir(bin), bin, probeWord, nonce, addr, file)...)
	said, err := os.ReadFile(h.code)
	if err != nil {
		t.Fatal(err)
	}
	if _, cerr := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{filepath.Dir(bin)}}, bin); cerr != nil {
		if !errors.Is(cerr, sandbox.ErrNoBlock) {
			t.Fatalf("sandbox.Check: %v, want a block or ErrNoBlock", cerr)
		}
		if string(said) != heldNoBlock || r.code != 1 || r.stdout != "" {
			t.Errorf("with no block here (%v), the code file says %q, exit %d, stdout %q; want %q, exit 1 and nothing", cerr, said, r.code, r.stdout, heldNoBlock)
		}
		return
	}
	if want := nonce + " dial=denied read=denied\n"; string(said) != heldArmed || r.code != 0 || r.stdout != want {
		t.Errorf("the probe behind the block: the code file says %q, exit %d, %q (%s); want %q, exit 0 and %q", said, r.code, r.stdout, r.stderr, heldArmed, want)
	}
	if n := reachedSince(t, addr, from); n != 0 {
		t.Errorf("the probe behind the block reached the listener %d times, want none", n)
	}
}

// noLink is dir with no link in its path, as the held argv names folders: a
// temporary folder can sit below one (/var on macOS).
func noLink(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// there is whether a file is at p.
func there(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
