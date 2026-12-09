package proof_test

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// preparing is a Sandbox that keeps every Prepare it is asked.
type preparing struct {
	port.Sandbox
	asked *[]model.Prepare
}

func (s preparing) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	*s.asked = append(*s.asked, p)
	return s.Sandbox.Prepare(ctx, p)
}

// TestAProofRunLinksNoResolveFromFolder: a cell is keyed by the tool, its
// version and the plugin's (Inputs), and not by the content of a resolve-from
// folder, so a run links one only when its Request carries one, and then it
// writes no grid: a Request with the zero Resolve gives every Prepare the zero
// Link, and RunHeld, whose cells are kept as proven, refuses a Resolve
// (ErrResolveUnkeyed) before it asks any folder. A grid-writing run that
// linked one would find the tool's plugins in a folder whose content stands in
// no key, and keep a cell proven with other plugins there. Whoever lets such a
// run link one puts its content in Inputs and changes this test. Risk: a
// plugin moved in the resolve-from folder, under the same versions, kept as
// proven.
func TestAProofRunLinksNoResolveFromFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.say(1, "")
	r.say(2, "no-x src/a.go message\n")
	var asked []model.Prepare
	ports := r.w.Ports()
	ports.Sandbox = preparing{Sandbox: ports.Sandbox, asked: &asked}
	cells, err := proof.Run(t.Context(), ports, r.request(model.Isolated, theCase(3, "src/a.go")))
	if err != nil || len(cells) != 1 || cells[0].Result != model.TruthPass {
		t.Fatalf("the run: %+v, %v", cells, err)
	}
	if len(asked) != 2 {
		t.Fatalf("asked %d folders, want 2, one a side", len(asked))
	}
	for i, p := range asked {
		if p.Resolve != (model.Link{}) {
			t.Errorf("folder %d links %+v, and no key holds its content", i+1, p.Resolve)
		}
	}
}

// TestARunWithAResolveLinksItIntoEveryFolder: Run, which writes no grid,
// hands the Request's Resolve to every Prepare of a job, one a side.
func TestARunWithAResolveLinksItIntoEveryFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.say(1, "")
	r.say(2, "no-x src/a.go message\n")
	var asked []model.Prepare
	ports := r.w.Ports()
	ports.Sandbox = preparing{Sandbox: ports.Sandbox, asked: &asked}
	req := r.request(model.Isolated, theCase(3, "src/a.go"))
	req.Resolve = model.Link{Path: "deps", Dir: t.TempDir()}
	if _, err := proof.Run(t.Context(), ports, req); err != nil {
		t.Fatalf("the run: %v", err)
	}
	if len(asked) != 2 {
		t.Fatalf("asked %d folders, want 2, one a side", len(asked))
	}
	for i, p := range asked {
		if p.Resolve != req.Resolve {
			t.Errorf("folder %d links %+v, want %+v", i+1, p.Resolve, req.Resolve)
		}
	}
}

// TestARunThatWritesAGridRefusesAResolve: RunHeld refuses a Resolve before it
// asks any folder, so no cell of a grid rests on a folder no key holds.
func TestARunThatWritesAGridRefusesAResolve(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	var asked []model.Prepare
	ports := r.w.Ports()
	ports.Sandbox = preparing{Sandbox: ports.Sandbox, asked: &asked}
	req := r.request(model.Isolated, theCase(3, "src/a.go"))
	req.Resolve = model.Link{Path: "deps", Dir: t.TempDir()}
	if _, err := proof.RunHeld(t.Context(), ports, req); !errors.Is(err, proof.ErrResolveUnkeyed) {
		t.Fatalf("err = %v, want ErrResolveUnkeyed", err)
	}
	if len(asked) != 0 {
		t.Fatalf("asked %d folders, want none", len(asked))
	}
}
