package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// restartCheck is the check a restart asks of the book: the world's history
// against origin/main, with nothing to replay.
func restartCheck(t *testing.T, w *porttest.World, root model.Root) *coreapi.CheckAsk {
	t.Helper()
	p := w.Ports()
	return &coreapi.CheckAsk{Root: root, BaseRef: "origin/main", Replay: noReplay(t),
		OpenHistory: func() (port.History, error) { return p.History, nil }}
}

// restartWorld is checkWorld over r, with an identity to name who made a change.
func restartWorld(t *testing.T, r porttest.Repo) (*porttest.World, model.Root) {
	t.Helper()
	r.Who = &model.Identity{Name: "Ada", Email: "ada@example.org"}
	return checkWorld(t, r)
}

// TestARestartReplacesTheHistoryWithOneLineThatNamesItsLastEntry (gragas#2603):
// two changes, then a restart: history.jsonl is one restart line that names
// the old last entry and keeps no slug of the old lines, ids.lock is kept byte
// for byte, validate finds nothing, and a second restart has nothing to do.
// Risk: a public history that still holds the private one's lines.
func TestARestartReplacesTheHistoryWithOneLineThatNamesItsLastEntry(t *testing.T) {
	t.Parallel()
	w, root := restartWorld(t, checkRepo(checkFiles(guardRules, ""), nil))
	ctx := context.Background()
	for i, statement := range []string{"Return errors, do not panic.", "Name the call that failed."} {
		req := model.NewRule{Part: "go", Concern: "errors", Statement: statement, Strength: model.Must}
		ask := changeAsk(root, "gragas rule new")
		ask.Run = []string{"run-1", "run-2"}[i]
		c, ref, err := coreapi.RuleNew(ctx, w.Ports(), ask, req)
		if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
			t.Fatalf("rule new %d: %+v", i+1, out)
		}
	}
	old, lock := read(t, w, root, "book/history.jsonl"), read(t, w, root, "book/ids.lock")
	if rows(old) != 2 {
		t.Fatalf("the history before:\n%s", old)
	}
	last := lifecycle.ReadFile([]byte(old)).Last()

	req := model.RestartHistory{Reason: "the book goes public", Why: model.Why{New: &model.NewDecision{Slug: "go-public", Title: "Go public", Text: "The book is published."}}}
	ask := changeAsk(root, `gragas history restart --reason "the book goes public"`)
	ask.Run = "run-3"
	rc, ref, err := coreapi.HistoryRestart(ctx, w.Ports(), ask, restartCheck(t, w, root), req)
	if out := applied(t, rc, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("restart: %+v", out)
	}

	now := read(t, w, root, "book/history.jsonl")
	c := lifecycle.ReadFile([]byte(now))
	r, ok := c.Restart()
	if rows(now) != 1 || !ok || len(c.Findings) != 0 || len(c.Skipped) != 0 {
		t.Fatalf("the history after:\n%s\nfindings %v", now, c.Findings)
	}
	if r.Restarts != last || r.Reason != req.Reason || r.Decision != "go-public" || r.Engine != ask.Engine || r.Tree == "" || r.IDsLock == "" {
		t.Errorf("the restart %+v; want it to name %s, the reason, the decision and the engine", r.HistoryEntry, last)
	}
	if strings.Contains(now, "rule:go.errors") {
		t.Errorf("the restart keeps an entity of the old lines:\n%s", now)
	}
	if got := read(t, w, root, "book/ids.lock"); got != lock {
		t.Errorf("ids.lock moved:\n%s\nwant\n%s", got, lock)
	}
	if !strings.Contains(read(t, w, root, "book/decisions.yaml"), "slug: go-public") {
		t.Error("the new decision is not written")
	}
	v, err := coreapi.Validate(ctx, w.Ports(), root, "")
	if err != nil || len(v.Findings) != 0 {
		t.Fatalf("validate after the restart: %v %v", v.Findings, err)
	}

	again := changeAsk(root, `gragas history restart --reason "the book goes public"`)
	again.Run = "run-4"
	cite := model.RestartHistory{Reason: req.Reason, Why: model.Why{Cite: "go-public"}}
	rc, ref, err = coreapi.HistoryRestart(ctx, w.Ports(), again, restartCheck(t, w, root), cite)
	if out := applied(t, rc, ref, err); out.Word != model.Done || !out.Nothing {
		t.Errorf("a second restart: %+v, want done with nothing to do", out)
	}
	if read(t, w, root, "book/history.jsonl") != now {
		t.Error("a second restart wrote the history")
	}
}

// TestARestartIsRefusedWhileCheckListsAFinding (gragas#2603): a status
// committed by hand is a gate finding, and the restart is refused naming
// check, with nothing written. Risk: a restart wipes out the lines that would
// have shown a change made with no entry.
func TestARestartIsRefusedWhileCheckListsAFinding(t *testing.T) {
	t.Parallel()
	byHand := strings.Replace(guardRules, "status: proposed", "status: active", 1)
	w, root := restartWorld(t, checkRepo(checkFiles(guardRules, ""), checkFiles(byHand, "")))
	ctx := context.Background()
	req := model.RestartHistory{Reason: "the book goes public", Why: why()}
	c, ref, err := coreapi.HistoryRestart(ctx, w.Ports(), changeAsk(root, "gragas history restart"), restartCheck(t, w, root), req)
	if err != nil || c != nil || ref == nil || ref.Word() != model.Refused || !strings.Contains(ref.Hint(), "gragas check") {
		t.Fatalf("change %v, ref %v, err %v; want refused naming gragas check", c, ref, err)
	}
}
