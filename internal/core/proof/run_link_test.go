package proof_test

import (
	"context"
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
// folder, since no folder proof.Run makes links one: every Prepare it asks
// carries the zero Link. A run that linked one would find the tool's plugins
// in a folder whose content stands in no key, and keep a cell proven with
// other plugins there. Whoever links one puts its content in Inputs and
// changes this test. Risk: a plugin moved in the resolve-from folder, under
// the same versions, kept as proven.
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
