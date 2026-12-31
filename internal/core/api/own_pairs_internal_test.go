package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheProjectsExamplesAreMaskedForReviewersAndAgents: a project's examples
// stand in the files written for agents with a listed name hidden, in their
// paths and in their text (spec S39, S71).
//
// Risk: a name the list hides is written into a file the project commits.
func TestTheProjectsExamplesAreMaskedForReviewersAndAgents(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", digest.Hex([]byte(name))+"\n")
	rulebook := w.Seed("/book", map[string]string{"pairs/go.a.1/1/good.go": "package a\n", "pairs/go.a.1/1/bad.go": "package b\n"})
	root := w.Seed("/work", map[string]string{name + "/good.go": "// " + name + " good\n", name + "/bad.go": "// " + name + " bad\n"})
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Statement: "Keep it short.", Pairs: []model.Pair{{Number: 1, Target: model.TargetSource}}}}}
	l := project.Loaded{Root: root, Folder: ".", PinPath: "gragas.json", Pin: model.Pin{Changes: []model.PinChange{
		{Rule: "go.a.1", Examples: &model.PinExamples{Good: name + "/good.go", Bad: name + "/bad.go"}, Reason: "Ours."},
	}}}
	said, err := agentChanged(t.Context(), w.Ports().Owned, "/names", l, book, "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := said.withOwnPairs(t.Context(), ownOf{w.Ports(), l, tracking(w, root, name+"/good.go", name+"/bad.go")}, inOne(rulebook), book, "2026-12-31", noPair)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pairs("go.a.1", 1)
	if err != nil || got == nil {
		t.Fatalf("the pair = %v, %v", got, err)
	}
	for what, text := range map[string]string{"good path": got.Good.File, "bad path": got.Bad.File, "good text": got.Good.Text, "bad text": got.Bad.Text} {
		if strings.Contains(text, name) || text == "" {
			t.Errorf("the %s is %q", what, text)
		}
	}
}

// inOne reads every rule's pairs in the release at root.
func inOne(root model.Root) examplesOf {
	return func(id model.RuleID) (model.Root, model.RuleID) { return root, id }
}

func noPair(model.RuleID, int) (*model.RulePair, error) { return nil, nil }

// tracking is a history of root whose index holds files.
func tracking(w *porttest.World, root model.Root, files ...string) func() (port.History, error) {
	index := map[string]string{}
	for _, f := range files {
		index[f] = "x"
	}
	w.SeedRepo(root, porttest.Repo{Index: index})
	return func() (port.History, error) { return w.Ports().History, nil }
}

// TestAnExampleGitDoesNotTrackIsInNoFileForAgents: an example is read only
// where git tracks that very path, so that no file it ignores, which may hold a
// secret, is written into a file the project commits (spec S39, S71). The
// release's pair stands until then.
func TestAnExampleGitDoesNotTrackIsInNoFileForAgents(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Statement: "Keep it short.", Pairs: []model.Pair{{Number: 1, Target: model.TargetSource}}}}}
	for name, c := range map[string]struct {
		tracked []string
		noGit   bool
		own     bool
	}{
		"tracked":               {tracked: []string{"ex/good.go", "ex/bad.go"}, own: true},
		"not tracked":           {tracked: []string{"ex/good.go"}},
		"tracked in other case": {tracked: []string{"ex/good.go", "ex/Bad.go"}},
		"no history":            {noGit: true},
	} {
		w := porttest.NewWorld(t)
		rulebook := w.Seed("/book", map[string]string{"pairs/go.a.1/1/good.go": "package a\n", "pairs/go.a.1/1/bad.go": "package b\n"})
		root := w.Seed("/work", map[string]string{"ex/good.go": "package mine\n", "ex/bad.go": "const key = \"secret\"\n"})
		of := ownOf{p: w.Ports(), l: project.Loaded{Root: root, Folder: ".", PinPath: "gragas.json", Pin: model.Pin{Changes: []model.PinChange{
			{Rule: "go.a.1", Examples: &model.PinExamples{Good: "ex/good.go", Bad: "ex/bad.go"}, Reason: "Ours."},
		}}}}
		if !c.noGit {
			of.open = tracking(w, root, c.tracked...)
		}
		said := AgentSaid{say: func(s string) string { return s }}
		pairs, err := said.withOwnPairs(t.Context(), of, inOne(rulebook), book, "2026-12-31", noPair)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := pairs("go.a.1", 1)
		if err != nil || (got != nil) != c.own {
			t.Errorf("%s: the project's pair = %+v, %v; want it: %v", name, got, err, c.own)
		}
	}
}
