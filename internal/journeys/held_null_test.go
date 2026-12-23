package journeys

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/sandbox"
)

// TestAHeldProgramReadsAndWritesTheNullDevice: behind gragas's held child a
// program opens the null device to write and to read, as the same program does
// with no block. On a system that has no block (sandbox.ErrNoSystem), the code
// file says so and the program never runs. A host that sets no block where its
// system has one, one whose null device is not the system's own among them, is
// red with the error, by intent.
//
// What it costs when this fails: a tool that ends at its start for want of the
// null device.
func TestAHeldProgramReadsAndWritesTheNullDevice(t *testing.T) {
	t.Parallel()
	h := newHeldRun(t)
	devices := map[string]string{"DEVICES": os.DevNull}
	if _, err := sandbox.Check(sandbox.Folders{ReadWrite: []string{h.rw}, ReadOnly: []string{h.ro}}, h.writer); err != nil {
		if !errors.Is(err, sandbox.ErrNoSystem) {
			t.Fatalf("sandbox.Check: %v, want a block, or a system that has none", err)
		}
		if said, r := h.ranAs(t, h.rw, devices, h.argv()); said != heldNoBlock || r.code != 1 || r.stdout != "" {
			t.Errorf("with no block here (%v), the code file says %q, exit %d, stdout %q; want %q, exit 1 and nothing", err, said, r.code, r.stdout, heldNoBlock)
		}
		return
	}
	const want = "null write=done read=done\n"
	said, r := h.ranAs(t, h.rw, devices, h.argv())
	if said != heldArmed || r.code != 0 || r.stdout != want {
		t.Errorf("blocked: the code file says %q, exit %d, %q (%s); want %q, exit 0 and %q", said, r.code, r.stdout, r.stderr, heldArmed, want)
	}
	c := commandOf(t, h.writer, h.rw, devices)
	c.Stdout = nil
	out, err := c.Output()
	if err != nil || strings.ReplaceAll(string(out), "\r\n", "\n") != want {
		t.Errorf("the open control: %q, %v; want %q", out, err, want)
	}
}
