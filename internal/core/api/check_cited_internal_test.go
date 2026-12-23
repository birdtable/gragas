package coreapi

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Risk: a retired or renumbered rule's id listed as missing, or a made-up one
// not listed.
func TestACitationIsMissingOnlyWhenItsIDWasNeverIssued(t *testing.T) {
	t.Parallel()
	known := issuedIDs{ids: map[model.RuleID]bool{}, concerns: map[string]bool{}}
	known.add(model.Book{Rules: []model.Rule{
		{ID: "go.errors.2", Aliases: []model.RuleID{"go.faults.1"}},
		{ID: "go.errors.3", ReplacedBy: "go.errors.2"},
	}})
	for span, missing := range map[string]bool{
		"go.errors.99": true, "go.faults.2": true,
		"go.errors.2": false, "go.errors.3": false, "go.faults.1": false,
		"go.nothing.3": false, "go.errors": false, "go.errors.": false, "go.errors.1a": false,
	} {
		if got := known.missing(span); got != missing {
			t.Errorf("missing(%q) = %v, want %v", span, got, missing)
		}
	}
	if known.missing("") {
		t.Error("an empty span is listed as a missing id")
	}
}

// Risk: a fenced or unclosed span read as a citation.
func TestOnlyAnInlineCodeSpanIsRead(t *testing.T) {
	t.Parallel()
	for line, want := range map[string][]string{
		"a `x.y.1` b ``x.y.2`` c":  {"x.y.1", "x.y.2"},
		"`` ` `` then `x.y.3`":     {"`", "x.y.3"},
		"an ` unclosed x.y.4":      nil,
		"``` not closed `x.y.5`":   {"x.y.5"},
		"no span at all for x.y.6": nil,
	} {
		if got := codeSpans(line); !slices.Equal(got, want) {
			t.Errorf("codeSpans(%q) = %q, want %q", line, got, want)
		}
	}
	for line, want := range map[string]string{
		"```go": "```", "  ~~~~": "~~~~", "> ```": "```", "```a` b": "", "``x``": "", "text ```": "",
	} {
		if got := fenceMark(line); got != want {
			t.Errorf("fenceMark(%q) = %q, want %q", line, got, want)
		}
	}
}

// Risk: every id of a parent listed as missing when the parent is not read.
func TestAParentThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	known := issuedIDs{ids: map[model.RuleID]bool{}, concerns: map[string]bool{}}
	b := model.Book{Identity: model.RulebookIdentity{Kind: model.KindOverlay, Extends: &model.Extends{Rulebook: "base", Version: "1.0.0", SourceRefused: true}}}
	if err := known.parents(context.Background(), port.Ports{}, Releases{}, b); err == nil {
		t.Error("no error")
	}
}
