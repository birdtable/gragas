package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestProjectInitOverALockWithNoPinNamesThePinToBringBack: a set up project
// whose pin is gone is refused with the pin named, and nothing is written.
// Risk: a refusal whose way leads to the next refusal.
func TestProjectInitOverALockWithNoPinNamesThePinToBringBack(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("init = %+v", out)
	}
	if err := w.Ports().Writer.Remove(root, ".gragas/pin.json"); err != nil {
		t.Fatal(err)
	}
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Refusal == nil || !strings.Contains(out.Refusal.Hint(), "bring back .gragas/pin.json") {
		t.Errorf("init with the pin gone = %s, %+v; want a refusal that says to bring back the pin", out.Word, out)
	}
	if out.Refusal != nil && !out.Refusal.Advice() {
		t.Errorf("the hint %q is handed over as a line to type, want advice", out.Refusal.Hint())
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("init with the pin gone wrote a pin")
	}
}
