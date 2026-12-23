package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

func (s *session) PluginLockApprovals(context.Context) ([]model.PluginApproval, error) {
	return s.lock, s.err
}

func (s *session) PluginLockApprove(context.Context) ([]model.PluginApproval, error) {
	if s.err == nil && s.applyErr == nil {
		s.lockApplied++
	}
	if s.applyErr != nil {
		return s.lock, s.applyErr
	}
	return s.lock, s.err
}

func lockOf(names ...string) []model.PluginApproval {
	var out []model.PluginApproval
	for _, n := range names {
		a := shownPlugin()
		a.Name = n
		out = append(out, a)
	}
	return out
}

// TestApproveFromLockWithoutApplyPlansAndEndsOnTheApplyLine: the dry run draws
// each locked plugin, approves none and ends on the line to type. Planted
// failure: the dry run calls the record. Risk: an approval of the whole lock
// before anyone has read it.
func TestApproveFromLockWithoutApplyPlansAndEndsOnTheApplyLine(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha", "beta")}
	run(t, s, "approve", "--from-lock")
	if s.lockApplied != 0 || s.ending == nil || s.ending.Word != model.Done {
		t.Fatalf("ending %+v, applied %d; want done and nothing approved", s.ending, s.lockApplied)
	}
	if want := "gragas plugin approve --from-lock --apply"; s.ending.Next != want {
		t.Errorf("next = %q, want %q", s.ending.Next, want)
	}
	screen := fmt.Sprint(s.ending.Lead)
	for _, want := range []string{"gragas plugin approve alpha@1.0.0", "gragas plugin approve beta@1.0.0"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the plan lacks %q: %s", want, screen)
		}
	}
}

// TestApproveFromLockWithApplyApprovesTheLock: --apply approves the lock in one
// call and says how many. Risk: a lock approved plugin by plugin from the
// shell, by a script that reads the lock.
func TestApproveFromLockWithApplyApprovesTheLock(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha", "beta"), apply: true}
	run(t, s, "approve", "--from-lock", "--apply")
	if s.lockApplied != 1 || s.ending.Word != model.Done || !strings.Contains(s.ending.What, "2 locked plugins are approved") {
		t.Errorf("applied %d, ending %+v; want the lock approved once and done", s.lockApplied, s.ending)
	}
}

// TestApproveFromLockRefusesABundleThatIsNotTheLocks: a bundle whose digest
// differs from the lock's ends refused, with the record not called as an
// approval. Risk: the lock's other plugins approved beside a changed one.
func TestApproveFromLockRefusesABundleThatIsNotTheLocks(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{false, true} {
		s := &session{lock: lockOf("alpha"), apply: apply, err: fmt.Errorf("%w: the bundle changed", coreapi.ErrDigestGiven)}
		run(t, s, "approve", "--from-lock")
		if s.ending == nil || s.ending.Word != model.Refused || s.lockApplied != 0 {
			t.Errorf("apply %v: ending %+v, applied %d; want refused and nothing approved", apply, s.ending, s.lockApplied)
		}
	}
	f := &session{err: errors.New("the record cannot be read")}
	run(t, f, "approve", "--from-lock")
	if f.ending.Word != model.Failed {
		t.Errorf("ending = %+v, want failed for a record that cannot be read", f.ending)
	}
}

// TestApproveFromLockWithNoLockSaysSoAndIsDone: no plugin in the lock, or no
// lock, is done with nothing to approve. Risk: an empty lock read as a failure
// that stops the rulebook's prepare step.
func TestApproveFromLockWithNoLockSaysSoAndIsDone(t *testing.T) {
	t.Parallel()
	s := &session{apply: true}
	run(t, s, "approve", "--from-lock", "--apply")
	if s.ending == nil || s.ending.Word != model.Done || s.lockApplied != 0 || !strings.Contains(s.ending.What, "no lock") {
		t.Errorf("ending %+v, applied %d; want done, saying there is no lock", s.ending, s.lockApplied)
	}
}

// TestApproveFromLockTakesNoNameAndNoDigest: a name or a digest beside the flag
// is refused, and a call with neither a name nor the flag is refused.
func TestApproveFromLockTakesNoNameAndNoDigest(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"approve", "--from-lock", "alpha"}, {"approve", "--from-lock", "--digest", string(dig)}, {"approve"}} {
		s := &session{lock: lockOf("alpha")}
		run(t, s, args...)
		if s.ending == nil || s.ending.Word != model.Refused || s.lockApplied != 0 {
			t.Errorf("%v: ending %+v, applied %d; want refused", args, s.ending, s.lockApplied)
		}
	}
}

// TestApproveFromLockNamesEachDigestTrusted: --apply gives every approved
// plugin's line with the bundle digest, so the record shows what was trusted.
// Planted failure: the lines left out. Risk: a lock trusted on a digest nobody
// saw.
func TestApproveFromLockNamesEachDigestTrusted(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha", "beta"), apply: true}
	run(t, s, "approve", "--from-lock", "--apply")
	screen := fmt.Sprint(s.ending.Lead)
	for _, n := range []string{"alpha", "beta"} {
		if want := n + "@1.0.0 approved as " + string(dig); !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
}

// TestApproveFromLockReportsAPartialWriteThenFails: a write that fails after
// one was made reports the one written, then ends failed. Planted failure: the
// ending drops the written ones. Risk: an approval on disk that no output says.
func TestApproveFromLockReportsAPartialWriteThenFails(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha"), apply: true, applyErr: errors.New("the record cannot be written"), json: true}
	run(t, s, "approve", "--from-lock", "--apply")
	if s.ending == nil || s.ending.Word != model.Failed || !strings.Contains(s.ending.What, "1 written before") {
		t.Fatalf("ending %+v, want failed naming the one written", s.ending)
	}
	if got, ok := s.doc.([]model.PluginApproval); !ok || len(got) != 1 {
		t.Errorf("document = %#v, want the one approval written", s.doc)
	}
	if screen := fmt.Sprint(s.ending.Lead); !strings.Contains(screen, "alpha@1.0.0 approved as "+string(dig)) {
		t.Errorf("the screen lacks the approval written: %s", screen)
	}
}

// TestAWithheldDigestLeavesNoApprovingLine: under --json a plan of the lock
// whose approvals came without their digests ends on the plan's own line.
//
// Risk: the line approves what was not shown, since it needs no digest.
// Planted: the apply line whatever the approvals hold.
func TestAWithheldDigestLeavesNoApprovingLine(t *testing.T) {
	t.Parallel()
	s := &session{json: true, lock: lockOf("alpha", "beta")}
	s.lock[1].Digest = ""
	run(t, s, "approve", "--from-lock")
	if want := "gragas plugin approve --from-lock"; s.ending == nil || s.ending.Next != want {
		t.Errorf("ending %+v, want next %q", s.ending, want)
	}
}
