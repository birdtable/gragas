package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

func effectiveGo() model.NewSource {
	return model.NewSource{Slug: "effective-go", Kind: "guide", Title: "Effective Go", Locator: "https://go.dev/doc/effective_go"}
}

// TestSourceNewAddsOneLineThatARuleCanCite: the source is one line of
// sources.jsonl and one entry, a second of its slug is refused, and rule edit
// then cites it beside nothing it takes away.
// Risk: a source is written that no rule can cite, or a slug is held twice.
func TestSourceNewAddsOneLineThatARuleCanCite(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA)
	ctx, ask := context.Background(), model.ChangeAsk{Root: root}
	plan, err := coreapi.PlanSourceNew(ctx, p, ask, "me", barred, effectiveGo())
	ruleApplied(t, p, root, plan, err)
	got, _ := w.File(root, "sources.jsonl")
	want := `{"kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go"}` + "\n"
	if got != want {
		t.Errorf("sources.jsonl is %q, want %q", got, want)
	}
	if _, err := coreapi.PlanSourceNew(ctx, p, ask, "me", barred, effectiveGo()); err == nil || !strings.Contains(err.Error(), "holds the source effective-go already") {
		t.Errorf("a slug the book holds: %v", err)
	}
}
