package journeys

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"
)

// A step that runs in a folder of the one made for it reads its dependencies
// through the link at the made folder's top, and writes the folder it runs in
// alone: that folder is the one read-write grant of the step, and the made
// folder and what is linked are read-only ones. internal/host/tool's tests
// hold the two lists; this journey holds what the built gragas's held child
// does with them.

// holding is the held child's argv with rw, the read-write folder of h, the
// read-only folders of more beside ro, and tool.
func (h held) holding(more []string, ro string, tool ...string) []string {
	a := h.argvOf(ro, tool...)
	var grants []string
	for _, dir := range more {
		grants = append(grants, "ro", dir)
	}
	return slices.Insert(a, slices.Index(a, "--"), grants...)
}

// TestAStepInAFolderOfTheMadeOneWritesThereAlone: behind gragas's held child,
// with the folder the program runs in read-write and the made folder above it
// and the linked folder read-only, a file is read through the link and a
// write in the run folder lands, while a write through the link and one in the
// made folder beside the run folder are refused (the program's exit 9,
// nothing written), where the same writes with no block land. Where the host
// gives no block, the code file says so and nothing is written.
//
// What it costs when this fails: a step's grant is not what its record says.
func TestAStepInAFolderOfTheMadeOneWritesThereAlone(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	made, linked := noLink(t, testenv.TempDir(t)), noLink(t, testenv.TempDir(t))
	h.rw = filepath.Join(made, "pkg")
	if err := os.Mkdir(h.rw, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "dep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(made, "node_modules")
	testenv.Link(t, linked, link)
	ran := func(out string, argv []string) (string, result) {
		t.Helper()
		if err := os.WriteFile(h.code, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		r := run(t, h.rw, map[string]string{"OUT": out}, argv...)
		said, err := os.ReadFile(h.code)
		if err != nil {
			t.Fatal(err)
		}
		return string(said), r
	}
	writing := h.holding([]string{made, linked}, h.ro, h.writer)
	if _, err := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{h.ro, made, linked}}, h.writer); err != nil {
		if !errors.Is(err, sandbox.ErrNoBlock) {
			t.Fatalf("sandbox.Check: %v, want a block or ErrNoBlock", err)
		}
		said, r := ran(h.rw, writing)
		if said != heldNoBlock || r.code != 1 || !strings.Contains(r.stderr, "gragas "+heldWord+": ") || there(filepath.Join(h.rw, "f")) {
			t.Errorf("with no block here (%v), the code file says %q, exit %d, stderr %q; want %q, exit 1, the child's line, and nothing written", err, said, r.code, r.stderr, heldNoBlock)
		}
		return
	}
	said, r := ran(h.rw, writing)
	if said != heldArmed || r.code != 0 || !there(filepath.Join(h.rw, "f")) {
		t.Fatalf("a write in the run folder: the code file says %q, exit %d (%s); want %q, exit 0 and the file written", said, r.code, r.stderr, heldArmed)
	}
	for _, row := range []struct{ claim, out, lands string }{
		{"a write through the link", link, linked},
		{"a write in the made folder beside the run folder", made, made},
	} {
		file := filepath.Join(row.lands, "f")
		said, r := ran(row.out, writing)
		if said != heldArmed || r.code != 9 || there(file) {
			t.Errorf("%s, blocked: the code file says %q, exit %d (%s), written %v; want %q, exit 9, nothing written", row.claim, said, r.code, r.stderr, there(file), heldArmed)
		}
		if code := h.open(t, row.out); code != 0 || !there(file) {
			t.Errorf("%s, the open control: exit %d, written %v; want 0 and the file", row.claim, code, there(file))
		}
		_ = os.Remove(file)
	}
	// The read through the link is the start check's probe's, which says
	// whether it reached the file it was given.
	bin := noLink(t, gragasBin(t))
	addr, _ := counting(t)
	const nonce = "0123456789abcdef0123456789abcdef"
	said, r = ran("", h.holding([]string{made, linked}, filepath.Dir(bin), bin, probeWord, nonce, addr, filepath.Join(link, "dep")))
	if want := nonce + " dial=denied read=reached\n"; said != heldArmed || r.code != 0 || r.stdout != want {
		t.Errorf("a read through the link: the code file says %q, exit %d, %q (%s); want %q, exit 0 and %q", said, r.code, r.stdout, r.stderr, heldArmed, want)
	}
}
