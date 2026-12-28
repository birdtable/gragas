package root

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheProposalShowsTheSetItsFindingsAndWhatItLeavesOut: an apply shows the
// tested set its cells propose, both versions of a tool run at two, the
// adapter and the engine, a note for a tested-set version no cell ran, and
// why plugins are left out; a proposal never made, a dry run's, shows
// nothing and is no part of the report. Risk: a yes at release given over a
// set prove never showed, or a claimed version with no column that nobody saw.
func TestTheProposalShowsTheSetItsFindingsAndWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	if got := proposalBlocks(coreapi.TestedProposal{}); got != nil || proposalOf(coreapi.TestedProposal{}) != nil {
		t.Fatalf("a proposal never made shows %v", got)
	}
	pr := coreapi.TestedProposal{
		Set: model.Tested{
			Tools:     []model.Version{{Name: "lint", Version: "2.1.0"}, {Name: "lint", Version: "2.2.0"}},
			Adapters:  []model.Version{{Name: "lint", Version: "1.0.0"}},
			MinEngine: "0.1.0",
		},
		Findings: []coreapi.TestedNote{{Says: "a tested-set version with no proof column", Of: "tool", Name: "lint", Version: "2.3.0"}},
		Unknown:  "plugins and kits: no proof run records their versions yet",
	}
	got := proposalBlocks(pr)
	want := []model.Block{
		model.Heading{Text: "the tested set these cells propose"},
		model.List{Items: []string{"lint 2.1.0", "lint 2.2.0", "lint adapter 1.0.0", "gragas 0.1.0 or later"}},
		model.Note{Text: "a tested-set version with no proof column: tool lint 2.3.0"},
		model.Note{Text: "not proposed: plugins and kits: no proof run records their versions yet"},
	}
	if !slices.EqualFunc(got, want, func(a, b model.Block) bool { return equalBlock(a, b) }) {
		t.Errorf("the blocks are %#v, want %#v", got, want)
	}
	if p := proposalOf(pr); p == nil || len(p.Set.Tools) != 2 {
		t.Errorf("the report's proposal is %v", p)
	}
}

func equalBlock(a, b model.Block) bool {
	la, okA := a.(model.List)
	lb, okB := b.(model.List)
	if okA || okB {
		return okA && okB && slices.Equal(la.Items, lb.Items)
	}
	return a == b
}

// TestProveSaysWhenCasesOfOtherRulesRunToo: a run held to some rules says how
// many cases of other rules its plan holds, and nothing where it holds none.
//
// Risk: a person who named one rule sees another run, with no word why.
func TestProveSaysWhenCasesOfOtherRulesRunToo(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{
		0: "",
		1: "1 case of another rule runs too: it places examples in a folder with one of the named rules'",
		2: "2 cases of other rules run too: they place examples in folders with the named rules'",
	} {
		var got []model.Block
		if want != "" {
			got = []model.Block{model.Note{Text: want}}
		}
		if have := alongside(coreapi.Proved{Alongside: n}); !slices.Equal(have, got) {
			t.Errorf("%d: the notes are %#v, want %#v", n, have, got)
		}
	}
}

// TestProveSaysWhatIsStillToProve: a run held to some rules that leaves cases
// of their tools with no fresh cell says how many and names the command that
// proves them.
//
// Risk: a person takes a rule's run for the proof a release asks for.
func TestProveSaysWhatIsStillToProve(t *testing.T) {
	t.Parallel()
	s := &session{p: newJournal(t, nil, "prove").p}
	if have := s.unproved(model.ProveRequest{}, coreapi.Proved{}); have != nil {
		t.Errorf("with nothing left the notes are %#v, want none", have)
	}
	for line, req := range map[string]model.ProveRequest{
		"gragas prove --apply":                  {Only: []string{"go.a.1"}, Force: true, Level: model.Isolated},
		"gragas prove --level isolated --apply": {Only: []string{"go.a.1"}, Force: true, Level: model.Isolated, LevelNamed: true},
	} {
		want := []model.Block{model.Note{Text: "2 cases of the same tools still to be proved before a release: " + line + " proves every rule"}}
		if have := s.unproved(req, coreapi.Proved{Unproved: 2}); !slices.Equal(have, want) {
			t.Errorf("the notes are %#v, want %#v", have, want)
		}
	}
}
