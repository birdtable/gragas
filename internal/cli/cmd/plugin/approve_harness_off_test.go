package plugin_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// shownHarness is the approval of a harness's plugin, off or opted in to.
func shownHarness(off bool) model.PluginApproval {
	return model.PluginApproval{Name: "fixture", Version: "1.0.0", Digest: dig, GrantsDigest: dig,
		Harness: &model.PluginHarness{Folder: ".harness/rules", Index: "INDEX.md", Off: off}}
}

// TestApproveSaysThatAHarnessIsOff: the screen of a harness the project is not
// opted in to says so, with the line that opts it in, alone and among the
// plugins of the lock; the screen of one it is opted in to does not.
//
// Risk: a yes to a bundle is read as a yes to its files. Planted: the row left
// out of the screen.
func TestApproveSaysThatAHarnessIsOff(t *testing.T) {
	t.Parallel()
	const line = "gragas init --agents fixture"
	for _, off := range []bool{true, false} {
		alone := &session{shown: shownHarness(off)}
		run(t, alone, "approve", "fixture")
		among := &session{lock: append(lockOf("alpha"), shownHarness(off))}
		run(t, among, "approve", "--from-lock")
		for name, s := range map[string]*session{"alone": alone, "of the lock": among} {
			if s.ending == nil || s.ending.Word != model.Done {
				t.Fatalf("%s, off %v: ending %+v, want done", name, off, s.ending)
			}
			if screen := fmt.Sprint(s.ending.Lead); strings.Contains(screen, line) != off || !strings.Contains(screen, ".harness/rules") {
				t.Errorf("%s, off %v: the screen is %s", name, off, screen)
			}
		}
	}
}

// TestApproveFromLockNamesARowItsReleaseDoesNotShip: such a row ends the run
// refused with nothing approved, and the next line opts the project out of the
// plugin the row names.
//
// Risk: a person is sent to a list that cannot mend the lock. Planted: the
// ending of any other refusal.
func TestApproveFromLockNamesARowItsReleaseDoesNotShip(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{false, true} {
		s := &session{apply: apply, err: &coreapi.UnshippedPlugin{Ref: model.PluginRef{Name: "fixture", Version: "1.0.0"}, Err: errors.New("the release ships no fixture@1.0.0")}}
		run(t, s, "approve", "--from-lock")
		if s.ending == nil || s.ending.Word != model.Refused || s.lockApplied != 0 || s.ending.Next != "<gragas><init><--no-agents><fixture>" {
			t.Errorf("apply %v: ending %+v, applied %d; want refused, on the line that opts out", apply, s.ending, s.lockApplied)
		}
	}
}
