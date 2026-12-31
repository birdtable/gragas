package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWaiveWithoutAnAskedFieldWritesNothing: waive writes no skip that lacks a
// field the project asks for, and says which, who asks and the line.
//
// Risk: the command writes a line the next check fails.
func TestAWaiveWithoutAnAskedFieldWritesNothing(t *testing.T) {
	t.Parallel()
	u, sum := parted(t)
	asked := upPin(u.pin)
	asked = asked[:strings.LastIndex(asked, "}")] + `,"require":["approved_by"]}`
	if u.files == nil {
		u.files = map[string]string{}
	}
	u.files[pinFile] = asked
	w := upWorld(t, u)
	fetchedInto(t, w, sum)
	_, r, err := coreapi.Waive(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
		model.WaiveRule{Rule: "std.errors.2", Path: "internal/legacy/a.go", Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"})
	if err != nil || r == nil {
		t.Fatalf("refused %+v, err %v; want the refusal", r, err)
	}
	if got := r.Observed(); got != "a skip of std.errors.2 needs approved_by, which the project asks for" {
		t.Errorf("refused in %q", got)
	}
	if got := r.Hint(); !r.Advice() || !strings.Contains(got, `"approved_by": "<who agreed>"`) {
		t.Errorf("the hint is %q", got)
	}
}
