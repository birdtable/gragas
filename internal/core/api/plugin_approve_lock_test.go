package coreapi_test

import (
	"context"
	"errors"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestApproveLockApprovesEveryPluginTheLockNames: each of the three locked
// plugins is recorded for its bundle's digest and answered recorded, and
// ShowLock before it records nothing. Planted failure: the loop stops after
// the first. Risk: a lock half approved.
func TestApproveLockApprovesEveryPluginTheLockNames(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	ctx := context.Background()
	tr := w.Ports().Trust
	shown, err := coreapi.ShowLock(ctx, b, tr, nil, "r")
	if err != nil || len(shown) != 3 {
		t.Fatalf("ShowLock = %d plugins, %v; want the lock's three", len(shown), err)
	}
	for _, a := range shown {
		if a.Approved || a.Recorded {
			t.Errorf("ShowLock %s@%s = %+v, want nothing approved", a.Name, a.Version, a)
		}
	}
	got, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", rowsOf(t, shown))
	if err != nil || len(got) != 3 {
		t.Fatalf("ApproveLock = %d plugins, %v; want the lock's three", len(got), err)
	}
	for _, a := range got {
		if ok, err := tr.Approved(ctx, a.Digest); err != nil || !ok || !a.Recorded {
			t.Errorf("%s@%s approved = %v, %v, recorded %v; want approved for its digest", a.Name, a.Version, ok, err, a.Recorded)
		}
	}
}

// TestApproveLockApprovesNothingWhenOneBundleChanged: one bundle whose module
// changed after the lock is ErrDigest, and the two others are not approved
// either. Planted failure: each judged and approved in one pass. Risk: a
// changed plugin refused while its neighbours are trusted.
func TestApproveLockApprovesNothingWhenOneBundleChanged(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	ctx := context.Background()
	tr := w.Ports().Trust
	before, err := coreapi.ShowLock(ctx, b, tr, nil, "r")
	if err != nil || len(before) != 3 {
		t.Fatalf("ShowLock = %d plugins, %v; want the lock's three", len(before), err)
	}
	if err := b.Change("r", model.PluginRef{Name: "zed", Version: "2.0.0"}, append(listWasm(), 'x')); err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", rowsOf(t, before))
	if !errors.Is(err, port.ErrDigest) || len(got) != 0 {
		t.Fatalf("ApproveLock = %+v, %v; want ErrDigest and no answer", got, err)
	}
	for _, a := range before {
		if ok, err := tr.Approved(ctx, a.Digest); err != nil || ok {
			t.Errorf("%s@%s approved = %v, %v after a refused lock; want nothing approved", a.Name, a.Version, ok, err)
		}
	}
}

// TestApproveLockWithNoLockIsNoPluginAndNoError: a root whose lock names none
// is an empty answer, never an error. Risk: a fresh project failing the
// rulebook's prepare step.
func TestApproveLockWithNoLockIsNoPluginAndNoError(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	got, err := coreapi.ApproveLock(context.Background(), b, w.Ports().Trust, nil, "no-such-root", "")
	if err != nil || len(got) != 0 {
		t.Errorf("ApproveLock = %+v, %v; want none and no error", got, err)
	}
}

// failSecond is a Trust whose second Approve fails.
type failSecond struct {
	port.Trust
	n int
}

func (f *failSecond) Approve(ctx context.Context, a model.Approval) error {
	f.n++
	if f.n == 2 {
		return errors.New("the record cannot be written")
	}
	return f.Trust.Approve(ctx, a)
}

// TestApproveLockReportsTheApprovalsWrittenBeforeAFailedWrite: the second
// write fails, and the answer is the one already written with the error.
// Planted failure: the answer dropped on error. Risk: an approval on disk that
// nothing reports.
func TestApproveLockReportsTheApprovalsWrittenBeforeAFailedWrite(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	ctx := context.Background()
	tr := &failSecond{Trust: w.Ports().Trust}
	shown, err := coreapi.ShowLock(ctx, b, tr, nil, "r")
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", rowsOf(t, shown))
	if err == nil || len(got) != 1 || !got[0].Recorded {
		t.Fatalf("ApproveLock = %+v, %v; want the first approval recorded and the error", got, err)
	}
	if ok, err := tr.Approved(ctx, got[0].Digest); err != nil || !ok {
		t.Errorf("the first approval is on record = %v, %v; want true", ok, err)
	}
}
