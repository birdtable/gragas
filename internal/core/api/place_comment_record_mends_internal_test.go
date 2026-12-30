package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestACommentWithNoEntryIsRecordedAsCheckJudgesIt: a comment that names no
// entry is written under a rule judged in its file's unit, as check picks it,
// and its recorded line stays when another rule is now picked.
//
// Risk: the record is written under one rule and check asks for another, so a
// comment fails in the change that records it, or an upgrade drops its line.
func TestACommentWithNoEntryIsRecordedAsCheckJudgesIt(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	// no record can name a path with a colon
	files := map[string]string{"a.go": "package a //nolint\n", "a:b.go": "package a //nolint\n"}
	root := w.Seed("own", files)
	w.SeedRepo(root, porttest.Repo{Index: files})
	must := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active,
			Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: id, Severity: "error", RunPoint: model.RunCommit}}}
	}
	got := commentsSeen(t.Context(), commentsRead{
		tree: w.Ports().Tree, root: root, day: "2026-12-30", say: func(s string) string { return s },
		open: func() (port.History, error) { return w.Ports().History, nil },
		rows: []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}},
		// the first rule is of the part of web/ alone
		book:  model.Book{Rules: []model.Rule{must("ts.errors.1"), must("go.errors.1")}},
		units: []unit{{scope: project.Scope{Parts: []string{"go"}}}, {dir: "web", scope: project.Scope{Parts: []string{"ts"}}}},
	})
	if got.why != "" || len(got.open) != 1 || got.open[0].Rule != "go.errors.1" {
		t.Fatalf("got %q %+v, want one line under go.errors.1", got.why, got.open)
	}
	old := got.open[0]
	old.Rule = "go.gone.1"
	if kept := got.kept([]project.WeakerLine{old, old}); len(kept) != 1 {
		t.Errorf("kept %+v, want the one line the comment stands for", kept)
	}
}

// TestARecordThatWouldNotReadIsNotWritten: what renders but does not read back
// is left unwritten, and the plan says why.
//
// Risk: a plan writes a record that check refuses, or writes none and says
// nothing.
func TestARecordThatWouldNotReadIsNotWritten(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("own", map[string]string{"a.go": "package a\n"})
	s := &weakerSeen{done: map[string]bool{"lint": true}, open: []project.WeakerLine{{Tool: "lint", File: "a.go", Text: "x", Theirs: "y"}}}
	masked := func(string) string { return "masked" }
	if _, _, _, ok, unmade := s.weakerRecordWrite(w.Ports().Tree, root, "", masked); ok || len(unmade) != 1 || !slices.Equal(unmade[0].Lines, []string{"masked"}) {
		t.Errorf("written %v, said %+v; want nothing written and the reason", ok, unmade)
	}
}

// TestALineAtTheCapIsRecordedAndOneByteMoreIsNot: the record takes a line of
// maxCommentLine bytes and no longer one. Risk: a record that grows past what
// check reads back.
//
// boundary: maxCommentLine
func TestALineAtTheCapIsRecordedAndOneByteMoreIsNot(t *testing.T) {
	t.Parallel()
	at := strings.Repeat("a", maxCommentLine)
	if why := unholdable(at, "proj-root"); why != "" {
		t.Errorf("at the cap: %q", why)
	}
	if why := unholdable(at+"a", "proj-root"); why == "" {
		t.Error("one byte over the cap is taken")
	}
}
