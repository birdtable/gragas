package proof_test

import (
	"context"
	"errors"
	"testing"

	testenv "github.com/birdtable/go-testkit"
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

// TestAProofRunLinksNoResolveFromFolder: a run links a folder only when its
// Request or its job names one, so one with neither gives every Prepare the
// zero Link.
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
	req.Resolve = model.Link{Path: "deps", Dir: testenv.TempDir(t)}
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
	req.Resolve = model.Link{Path: "deps", Dir: testenv.TempDir(t)}
	if _, err := proof.RunHeld(t.Context(), ports, req); !errors.Is(err, proof.ErrResolveUnkeyed) {
		t.Fatalf("err = %v, want ErrResolveUnkeyed", err)
	}
	if len(asked) != 0 {
		t.Fatalf("asked %d folders, want none", len(asked))
	}
}

// TestARunThatWritesAGridLinksOnlyAKeyedFolder: a job's folder is linked by
// RunHeld when the job says what stands for it in the key, and refused before
// any folder is asked when it says nothing. Risk: a cell kept as proven that
// rests on a folder no key holds.
func TestARunThatWritesAGridLinksOnlyAKeyedFolder(t *testing.T) {
	t.Parallel()
	link := model.Link{Path: "deps", Dir: testenv.TempDir(t)}
	for name, c := range map[string]struct {
		resolved []string
		folders  int
		want     error
	}{
		"keyed":   {[]string{"typescript 6"}, 2, nil},
		"unkeyed": {nil, 0, proof.ErrResolveUnkeyed},
	} {
		r := newRig(t)
		r.say(1, "")
		r.say(2, "no-x src/a.go message\n")
		var asked []model.Prepare
		ports := r.w.Ports()
		ports.Sandbox = preparing{Sandbox: ports.Sandbox, asked: &asked}
		req := r.request(model.Isolated, theCase(3, "src/a.go"))
		req.Jobs[0].Resolve, req.Jobs[0].Resolved = link, c.resolved
		if _, err := proof.RunHeld(t.Context(), ports, req); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
		if len(asked) != c.folders {
			t.Errorf("%s: asked %d folders, want %d", name, len(asked), c.folders)
		}
		for _, p := range asked {
			if p.Resolve != link {
				t.Errorf("%s: a folder links %+v, want %+v", name, p.Resolve, link)
			}
		}
	}
}

// TestAResolvedPackageIsInTheCellsKey: the same case under another version of
// a linked package has another key, so its cell is stale.
func TestAResolvedPackageIsInTheCellsKey(t *testing.T) {
	t.Parallel()
	c := theCase(3, "src/a.go")
	seen := map[model.Digest]bool{}
	for _, resolved := range [][]string{nil, {"typescript 5"}, {"typescript 6"}, {"typescript 6", "eslint 10"}} {
		seen[proof.Inputs(proof.Job{Tool: "lint-a", Resolved: resolved, Cases: []proof.Case{c}}, c)] = true
	}
	if len(seen) != 4 {
		t.Errorf("%d keys over 4 sets of packages, want 4", len(seen))
	}
}

func (preparing) Floor() model.Level { return model.Isolated }
