package run

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

const (
	// wouldTitle heads the files of a plan that is only shown.
	wouldTitle = "Files that would change"
	// sinceLine is the line that lists what differs from an older commit.
	sinceLine = "gragas check --list --since <ref>"
)

// mover is a change that says which release it moves the project to, "" for
// none.
type mover interface{ MovesTo() string }

// Look shows the plan of p, which nothing applies, and gives it to keep. It
// ends done and names the line that would apply it, none where no file would
// change. A plan of nothing says what was compared, and one that can't be made
// ends as p's would.
func Look(ctx context.Context, h Host, p Plan, keep func(model.Plan)) int {
	out, ok := p.Change.Preview(ctx)
	if !ok && out.Word != model.Done {
		return endOutcome(h, p, out)
	}
	keep(out.Plan)
	if !ok {
		if n, named := p.Change.(namer); named && n.Unchanged() != "" {
			return h.End(Ending{Word: model.Done, What: p.masked(n.Unchanged()), Next: "to compare with an older commit, type " + sinceLine, Prose: true})
		}
		return endOutcome(h, p, out)
	}
	made := out.Plan
	next := "gragas preset --apply"
	if m, moves := p.Change.(mover); moves && m.MovesTo() != "" {
		next = "gragas upgrade --to " + m.MovesTo() + " --apply"
		if p.Rulebook != "" {
			next = "gragas upgrade --rulebook " + p.masked(p.Rulebook) + " --to " + m.MovesTo() + " --apply"
		}
	}
	if len(made.Files) == 0 {
		// the line of a yes is written only beside a file
		made.Record, made.Further, next = nil, nil, ""
	}
	blocks, _ := p.planBlocks(made)
	for i, b := range blocks {
		if head, ok := b.(model.Heading); ok && strings.EqualFold(head.Text, filesTitle) {
			blocks[i] = model.Heading{Text: wouldTitle}
		}
	}
	return h.End(Ending{Word: model.Done, What: "plan writes nothing", Next: next}, blocks...)
}
