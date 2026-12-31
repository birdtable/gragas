package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseTagWithALinkAtTheHistoryIsAnError: the error names the tag and
// the path, and no count of releases comes with it.
func TestAReleaseTagWithALinkAtTheHistoryIsAnError(t *testing.T) {
	t.Parallel()
	files := checkFiles("")
	r := checkRepo(files, nil)
	r.Tags = map[string]porttest.Rev{"v1.2.3": {Commit: "c-tagged", Files: files, Links: map[string]string{"book/history.jsonl": "elsewhere"}}}
	w, root := checkWorld(t, r)
	p := w.Ports()
	out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if !errors.Is(err, port.ErrLinked) || !strings.Contains(err.Error(), "v1.2.3") || !strings.Contains(err.Error(), "book/history.jsonl") {
		t.Fatalf("got %v (refused %v), want an error naming the tag and the path", err, ref)
	}
	if out.Releases != 0 {
		t.Errorf("%d release tags counted as read", out.Releases)
	}
}

// TestAReleaseTagWithALinkAboveTheHistoryNamesTheLink: the error names the
// folder that is the link.
func TestAReleaseTagWithALinkAboveTheHistoryNamesTheLink(t *testing.T) {
	t.Parallel()
	files := checkFiles("")
	r := checkRepo(files, nil)
	r.Tags = map[string]porttest.Rev{"v1.2.3": {Commit: "c-tagged", Files: map[string]string{}, Links: map[string]string{"book": "elsewhere"}}}
	w, root := checkWorld(t, r)
	p := w.Ports()
	_, _, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if !errors.Is(err, port.ErrLinked) || !strings.Contains(err.Error(), "symbolic link at book,") {
		t.Fatalf("got %v, want an error naming the folder that is the link", err)
	}
}

// noLinkTexts is a history that has no text for any link.
type noLinkTexts struct{ port.History }

func (noLinkTexts) LinkTexts(context.Context, model.Root, string) (map[string]string, error) {
	return map[string]string{}, nil
}

// TestATrackedLinkWithNoTextGetsARow: a row says the links were not
// read for names.
func TestATrackedLinkWithNoTextGetsARow(t *testing.T) {
	t.Parallel()
	a := trackedAudit(t, map[string]string{"docs/clean.md": "ok"}, map[string]string{"docs/clean.lnk": "elsewhere"})
	a.Names = listOf(t, "zorbquux")
	a.History = noLinkTexts{a.History}
	p := repoCheck(coreapi.CheckRepo(context.Background(), a))
	if rows := rowSaying(p, "the tracked links could not be read"); len(rows) != 1 {
		t.Errorf("rows %+v, want the one over the links", p.NotChecked)
	}
}

// TestTheNamesCheckReadsTheTextOfATrackedLink: the path a tracked link names
// is read for names, and counted nowhere.
func TestTheNamesCheckReadsTheTextOfATrackedLink(t *testing.T) {
	t.Parallel()
	a := trackedAudit(t, map[string]string{"docs/clean.md": "ok"}, map[string]string{"docs/clean.lnk": "../people/zorbquux"})
	a.Names = listOf(t, "zorbquux")
	p := repoCheck(coreapi.CheckRepo(context.Background(), a))
	var at []string
	for _, f := range p.Findings {
		if f.Kind == model.GateNames {
			at = append(at, f.Entity)
		}
	}
	if !slices.Equal(at, []string{"docs/clean.lnk:1"}) {
		t.Errorf("names findings at %q, want the link's text alone", at)
	}
}
