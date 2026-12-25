package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// rowsOf is the one digest over the plugins shown.
func rowsOf(t *testing.T, shown []model.PluginApproval) model.Digest {
	t.Helper()
	d, err := coreapi.LockRows(shown)
	if err != nil || !d.Formed() {
		t.Fatalf("LockRows = %q, %v; want a digest", d, err)
	}
	return d
}

// TestApproveLockTakesOnlyTheDigestOfTheRowsShown: no digest, a bundle's own
// digest and the digest of the lock before a plugin was added each approve
// nothing. The refusal names the plugins this machine has not approved, none
// of those it has, and not the digest that would be right.
//
// Risk: a line kept in a job approves a plugin that came into the lock later.
// Planted: the digest given is not compared.
func TestApproveLockTakesOnlyTheDigestOfTheRowsShown(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	ctx := context.Background()
	tr := w.Ports().Trust
	before, err := coreapi.ShowLock(ctx, b, tr, nil, "r")
	if err != nil {
		t.Fatal(err)
	}
	older := rowsOf(t, before)
	if _, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", older); err != nil {
		t.Fatalf("ApproveLock = %v, want the first lock approved", err)
	}
	b.Put("r", model.PluginRef{Name: "later", Version: "1.0.0"}, listManifest("later", "1.0.0"), listWasm())
	shown, err := coreapi.ShowLock(ctx, b, tr, nil, "r")
	if err != nil || len(shown) != 4 {
		t.Fatalf("ShowLock = %d plugins, %v; want four", len(shown), err)
	}
	right := rowsOf(t, shown)
	for name, given := range map[string]model.Digest{"none": "", "a bundle's own": shown[0].Digest, "the lock's before": older} {
		got, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", given)
		if !errors.Is(err, coreapi.ErrRowsDigest) || !coreapi.PluginRefused(err) || len(got) != 0 {
			t.Errorf("%s: ApproveLock = %+v, %v; want ErrRowsDigest and no answer", name, got, err)
			continue
		}
		if said := err.Error(); !strings.Contains(said, "later@1.0.0") || strings.Contains(said, "alpha@1.0.0") || strings.Contains(said, string(right)) {
			t.Errorf("%s: the refusal is %q; want later@1.0.0 alone named, and not the right digest", name, said)
		}
	}
	for _, a := range shown {
		if ok, err := tr.Approved(ctx, a.Digest); err != nil || ok != (a.Name != "later") {
			t.Errorf("%s@%s approved = %v, %v after the refusals", a.Name, a.Version, ok, err)
		}
	}
	if got, err := coreapi.ApproveLock(ctx, b, tr, nil, "r", right); err != nil || len(got) != 4 {
		t.Errorf("ApproveLock = %d plugins, %v; want the four approved for their digest", len(got), err)
	}
}

// TestApproveLockSaysADigestOfNoPlugin: a digest given where the lock names no
// plugin is refused, never an approval of nothing that ends well.
//
// Risk: a job whose lock is gone stays green. Planted: the empty lock answered
// before the digest is looked at.
func TestApproveLockSaysADigestOfNoPlugin(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	none := rowsOf(t, nil)
	got, err := coreapi.ApproveLock(context.Background(), b, w.Ports().Trust, nil, "no-such-root", none)
	if !errors.Is(err, coreapi.ErrRowsDigest) || len(got) != 0 {
		t.Errorf("ApproveLock = %+v, %v; want ErrRowsDigest", got, err)
	}
}

// TestLockRowsRefusesAPluginThatStandsTwice: two rows of one name and version
// have no digest, whether their bundles are the same or not.
//
// Risk: one of the two is approved unseen. Planted: the rows summed as they come.
func TestLockRowsRefusesAPluginThatStandsTwice(t *testing.T) {
	t.Parallel()
	a := model.PluginApproval{Name: "alpha", Version: "1.0.0", Digest: model.Digest("sha256:" + strings.Repeat("a", 64))}
	other := a
	other.Digest = model.Digest("sha256:" + strings.Repeat("b", 64))
	for _, second := range []model.PluginApproval{a, other} {
		if d, err := coreapi.LockRows([]model.PluginApproval{a, second}); !errors.Is(err, coreapi.ErrRowsDigest) || d != "" || !strings.Contains(err.Error(), "alpha@1.0.0") {
			t.Errorf("LockRows = %q, %v; want ErrRowsDigest naming alpha@1.0.0", d, err)
		}
	}
	next := a
	next.Version = "2.0.0"
	rowsOf(t, []model.PluginApproval{a, next})
}
