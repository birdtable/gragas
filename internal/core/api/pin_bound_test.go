package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAWaiveNeverWritesAPinLongerThanIsRead: one more skip on a pin just under
// the reader's bound is refused, and the pin stays as it was.
//
// Risk: gragas writes a pin it then cannot read. Planted: the new line spliced
// in and written without the bound.
func TestAWaiveNeverWritesAPinLongerThanIsRead(t *testing.T) {
	t.Parallel()
	u, sum := parted(t)
	long := paddedPin(upPin(u.pin))
	if u.files == nil {
		u.files = map[string]string{}
	}
	u.files[pinFile] = long
	w := upWorld(t, u)
	fetchedInto(t, w, sum)
	p := w.Ports()
	c, r, err := coreapi.Waive(t.Context(), p, model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
		model.WaiveRule{Rule: "std.errors.2", Path: "internal/legacy/a.go", Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"})
	if err != nil || r != nil {
		t.Fatalf("refused %v, err %v; want the change", r, err)
	}
	shown, planned := c.Preview(t.Context())
	if planned || !strings.Contains(shown.Refusal.Observed(), "longer than 1048576 bytes") {
		t.Errorf("the dry run ended %+v, want refused by the bound", shown)
	}
	out := c.Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "longer than 1048576 bytes") {
		t.Errorf("the apply ended %q (%+v), want refused by the bound", out.Word, out.Refusal)
	}
	after, err := p.Tree.ReadWithin(upRepo, pinFile, 2<<20, port.AnyName)
	if err != nil || string(after) != long {
		t.Errorf("the pin is %d bytes (%v), want the %d it was", len(after), err, len(long))
	}
}

// TestAPublishersYesNeverWritesAPinLongerThanIsRead: the yes that would take a
// pin just under the bound over it is refused, with every file as it was.
func TestAPublishersYesNeverWritesAPinLongerThanIsRead(t *testing.T) {
	t.Parallel()
	w, root := setUp(t, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
	files := heldFiles(t, w, root)
	files[pinFile] = paddedPin(files[pinFile])
	files[".git"] = "gitdir: elsewhere\n"
	root = w.Seed(string(root), files)
	before := heldFiles(t, w, root)
	out := yesIn(w, root, 1, "", "birch").Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "longer than 1048576 bytes") {
		t.Errorf("it ended %+v, want refused by the bound", out)
	}
	asBefore(t, before, heldFiles(t, w, root))
}

// paddedPin is pin with a skip line that brings it to ten bytes under the
// reader's bound.
func paddedPin(pin string) string {
	head := pin[:strings.LastIndex(pin, "}")] + `,"skip":[{"rule":"std.errors.1","reason":"`
	const tail = `"}]}`
	return head + strings.Repeat("x", 1<<20-10-len(head)-len(tail)) + tail
}
