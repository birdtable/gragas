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

func (s *session) PluginLockApprove(_ context.Context, d model.Digest) ([]model.PluginApproval, error) {
	s.lockGiven = append(s.lockGiven, d)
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
// each locked plugin, approves none and ends on the line to type, which holds
// the one digest over them. Planted
// failure: the dry run calls the record. Risk: an approval of the whole lock
// before anyone has read it.
func TestApproveFromLockWithoutApplyPlansAndEndsOnTheApplyLine(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha", "beta")}
	run(t, s, "approve", "--from-lock")
	if s.lockApplied != 0 || s.ending == nil || s.ending.Word != model.Done {
		t.Fatalf("ending %+v, applied %d; want done and nothing approved", s.ending, s.lockApplied)
	}
	rows, err := coreapi.LockRows(s.lock)
	if err != nil {
		t.Fatal(err)
	}
	if want := "gragas plugin approve --from-lock --digest " + string(rows) + " --apply"; s.ending.Next != want {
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
// call, for the digest given, and says how many. Risk: a lock approved plugin by plugin from the
// shell, by a script that reads the lock.
func TestApproveFromLockWithApplyApprovesTheLock(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha", "beta"), apply: true}
	run(t, s, "approve", "--from-lock", "--digest", string(dig), "--apply")
	if len(s.lockGiven) != 1 || s.lockGiven[0] != dig {
		t.Errorf("the approving call was handed %v, want the digest given", s.lockGiven)
	}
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

// TestApproveFromLockWithADigestAndNoPluginIsRefused: a digest given where the
// lock names no plugin ends refused, planned or applied.
//
// Risk: a job whose lock is gone stays green. Planted: the empty lock answered
// before the digest is looked at.
func TestApproveFromLockWithADigestAndNoPluginIsRefused(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{false, true} {
		s := &session{apply: apply}
		run(t, s, "approve", "--from-lock", "--digest", string(dig))
		if s.ending == nil || s.ending.Word != model.Refused || s.lockApplied != 0 || strings.Contains(s.ending.Next, "--apply") {
			t.Errorf("apply %v: ending %+v, applied %d; want refused with no approving line", apply, s.ending, s.lockApplied)
		}
	}
}

// TestApproveFromLockOfOtherRowsIsRefused: a digest that is not that of the
// lock's plugins ends refused, on the line that shows them.
//
// Risk: the refusal is read as a machine's failure, or ends on a line that
// approves. Planted: ErrRowsDigest left out of the refusals.
func TestApproveFromLockOfOtherRowsIsRefused(t *testing.T) {
	t.Parallel()
	s := &session{lock: lockOf("alpha"), apply: true, applyErr: fmt.Errorf("%w: another was given", coreapi.ErrRowsDigest)}
	run(t, s, "approve", "--from-lock", "--digest", string(dig), "--apply")
	if s.ending == nil || s.ending.Word != model.Refused || s.ending.Next != "gragas plugin approve --from-lock" {
		t.Errorf("ending %+v, want refused with the plan's line", s.ending)
	}
}

// TestApproveFromLockTakesNoName: a name beside the flag is refused, and a call
// with neither a name nor the flag is refused.
func TestApproveFromLockTakesNoName(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"approve", "--from-lock", "alpha"}, {"approve", "--from-lock", "alpha", "--digest", string(dig)}, {"approve"}} {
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
// Risk: a line with a digest over what was not shown.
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

// TestApproveFromLockEndsOnWhatWritesTheRowsItLacks: over a lock with no row for
// a plugin of its release, the plan and --apply end not ready on the line that
// writes the row, and no digest is said.
//
// Risk: a person sent to a listing that cannot help. Planted: the one next step
// for whatever is not ready.
func TestApproveFromLockEndsOnWhatWritesTheRowsItLacks(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{false, true} {
		gap := &coreapi.UnrowedLock{Plugins: []model.PluginRef{{Name: "beta", Version: "1.0.0"}}, Next: "gragas init"}
		s := &session{lock: lockOf("alpha"), apply: apply, err: gap}
		run(t, s, "approve", "--from-lock")
		if s.ending == nil || s.ending.Word != model.NotReady || s.ending.Next != "gragas init" || !strings.Contains(s.ending.What, "beta 1.0.0") || strings.Contains(s.ending.What, "sha256:") {
			t.Errorf("apply %v: ending %+v, want not ready on gragas init, naming beta", apply, s.ending)
		}
		s = &session{lock: lockOf("alpha"), apply: apply, err: &coreapi.UnrowedLock{Plugins: gap.Plugins, Next: "put the pin back", Prose: true}}
		run(t, s, "approve", "--from-lock")
		if s.ending == nil || s.ending.Word != model.NotReady || s.ending.Next != "put the pin back" || !s.ending.Prose {
			t.Errorf("apply %v: ending %+v, want not ready on words, and no line to type", apply, s.ending)
		}
	}
}
