package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// brokenRead is a tree whose disk fails at each read of the file at.
type brokenRead struct {
	port.Tree
	at string
}

func (b *brokenRead) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	if p == b.at {
		return nil, errors.New("input/output error")
	}
	return b.Tree.ReadWithin(root, p, limit, names)
}

// TestProjectInitOverAPlacedFileItCannotRead: a file the release places is
// read after the release was held to its hash. One that changed in
// between ends the run refused, with the line that reads it anew; a disk that
// fails there is no refusal and ends the run failed. Neither writes a file.
// Planted failure: a changed file ended failed, or a broken disk refused.
func TestProjectInitOverAPlacedFileItCannotRead(t *testing.T) {
	t.Parallel()
	const conf = "presets/standin/standin.conf"
	ended := func(t *testing.T, over func(port.Tree) port.Tree) coreapi.Outcome {
		t.Helper()
		w, root, f := projectInitWorldOf(t, placingRelease(t), "")
		p := w.Ports()
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
		p.Tree = over(p.Tree)
		c, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
		if err != nil {
			t.Fatal(err)
		}
		out := c.Apply(t.Context(), "")
		if got := filesOf(t, w, root); len(got) != 0 {
			t.Errorf("the run left %v", got)
		}
		return out
	}
	t.Run("changed", func(t *testing.T) {
		t.Parallel()
		out := ended(t, func(tree port.Tree) port.Tree { return &swapped{Tree: tree, at: conf} })
		if out.Word != model.Refused || out.Refusal == nil || out.Refusal.Hint() != "gragas init --kind project" ||
			!strings.Contains(out.Refusal.Observed(), "release 0.9.0 of fixture-parent: "+conf+" changed after") || out.Refusal.Advice() {
			t.Errorf("outcome = %+v, want the changed file refused, with a line to type", out)
		}
	})
	t.Run("a broken disk", func(t *testing.T) {
		t.Parallel()
		out := ended(t, func(tree port.Tree) port.Tree { return &brokenRead{Tree: tree, at: conf} })
		if out.Word != model.Failed || out.Refusal != nil || out.Cause == nil || !strings.Contains(out.Cause.Error(), "input/output error") {
			t.Errorf("outcome = %+v, want it failed", out)
		}
	})
}
