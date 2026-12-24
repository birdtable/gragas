package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestACheckTakenFromAnotherRulebookIsTheOneItReleased: a release's row with a
// source is held to that source's own line, by name, tool, publisher and digest.
// Risk: a rulebook releases files of its own under another publisher's name.
func TestACheckTakenFromAnotherRulebookIsTheOneItReleased(t *testing.T) {
	t.Parallel()
	digest, other := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	row := model.CheckerRecord{Name: "no-loops", Tool: "lint-a", Publisher: "sam", From: "base-rules", Digest: digest}
	code := []model.CheckerArtifact{{Name: "no-loops", Tool: "lint-a", Publisher: "sam", Digest: digest}}
	book := model.Book{Identity: model.RulebookIdentity{
		Name: "my-rules", Kind: model.KindOverlay, Extends: &model.Extends{Rulebook: "base-rules", Version: "1.0.0"},
		Imports: []model.Import{{Rulebook: "web-rules", Version: "2.0.0"}},
	}}
	parent := func(code []model.CheckerArtifact) format.Composed {
		return format.Composed{Parent: &format.Foreign{Rulebook: "base-rules", CheckerCode: code}}
	}
	imported := format.Composed{Imports: []format.Foreign{{Rulebook: "base-rules", CheckerCode: code}}}
	for name, c := range map[string]struct {
		row  model.CheckerRecord
		from format.Composed
		says string // "" where the row is taken
	}{
		"the parent's own":  {row, parent(code), ""},
		"an import's own":   {row, imported, ""},
		"another publisher": {with(row, func(r *model.CheckerRecord) { r.Publisher = "kim" }), parent(code), "whose release lists no such check"},
		"another tool":      {with(row, func(r *model.CheckerRecord) { r.Tool = "lint-b" }), parent(code), "whose release lists no such check"},
		"another name":      {with(row, func(r *model.CheckerRecord) { r.Name = "no-gotos" }), parent(code), "whose release lists no such check"},
		"other files":       {with(row, func(r *model.CheckerRecord) { r.Digest = other }), parent(code), "are not the ones"},
		"a source with no digest": {
			row, parent([]model.CheckerArtifact{{Name: "no-loops", Tool: "lint-a", Publisher: "sam"}}), "gives no digest for it",
		},
		"a parent that wasn't read": {row, format.Composed{ParentWhy: "it is not fetched"}, "is not read here: it is not fetched"},
		"an import that wasn't read": {
			with(row, func(r *model.CheckerRecord) { r.From = "web-rules" }),
			format.Composed{ImportWhy: map[string]string{"web-rules 2.0.0": "it is not fetched"}}, "is not read here: it is not fetched",
		},
		"a rulebook it doesn't take from": {
			with(row, func(r *model.CheckerRecord) { r.From = "other-rules" }), parent(code), "this rulebook names no such release",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := takenFrom(c.row, checkSourceOf(c.row.From, book, c.from))
			switch {
			case c.says == "" && err != nil:
				t.Fatalf("the row is refused: %v", err)
			case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
				t.Fatalf("got %v, want a refusal that says %q", err, c.says)
			}
		})
	}
}

// with is r with one change.
func with(r model.CheckerRecord, change func(*model.CheckerRecord)) model.CheckerRecord {
	change(&r)
	return r
}
