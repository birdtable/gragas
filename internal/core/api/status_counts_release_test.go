package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestCheckAndStatusSayTheSameCountsWithNoPlugin: over one project with no
// plugin installed, check and status give the same four numbers, with some rules
// left for each of the two reasons.
//
// Risk: status says fewer rules, or more, go unchecked than check does.
func TestCheckAndStatusSayTheSameCountsWithNoPlugin(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n"}, true)
	checked, left, lines, err := coreapi.CheckAndStatusLeft(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatal(err)
	}
	var said model.StatusLeft
	said.NoPlugin, said.NoPluginMust = checked.Left(false)
	said.OtherParts, said.OtherPartsMust = checked.Left(true)
	if left.NoPlugin == 0 || left.OtherParts == 0 {
		t.Fatalf("status counts %+v, want some of each; lines %q", left, lines)
	}
	if said != left {
		t.Errorf("check says %+v, status %+v", said, left)
	}
}

// TestStatusCountsWhereCheckIsNotReadyForAPlugin: with the tool's plugin
// installed and not approved, check leaves no rule for either reason, for it is
// not ready and says so, and status, which opens no plugin, counts as before.
//
// Risk: status drops its counts where check cannot run.
func TestStatusCountsWhereCheckIsNotReadyForAPlugin(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n"}, true)
	servedBy(w.World, l.Root, "golangci-lint", "1.0.0", "golangci-lint").OpenErr = port.ErrNotApproved
	checked, left, lines, err := coreapi.CheckAndStatusLeft(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatal(err)
	}
	var said model.StatusLeft
	said.NoPlugin, said.NoPluginMust = checked.Left(false)
	said.OtherParts, said.OtherPartsMust = checked.Left(true)
	if left.NoPlugin == 0 || left.OtherParts == 0 {
		t.Fatalf("status counts %+v, want some of each; lines %q", left, lines)
	}
	if said != (model.StatusLeft{}) || checked.Word() != model.NotReady {
		t.Errorf("check says %+v and ends %s, want no count and not ready", said, checked.Word())
	}
}
