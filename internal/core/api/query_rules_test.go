package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/core/format"
)

// TestTheGroupedAnswerHidesEachListedName: a listed name is hidden in an
// exemption's paths and reason, also of a rule that stands in two groups; two
// scopes whose ids hide to one text stay two.
// Risk: a listed name is printed, or a document holds one key twice and its
// reader drops a group.
func TestTheGroupedAnswerHidesEachListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zebra\nyak\n"))
	if err != nil {
		t.Fatal(err)
	}
	row := answer.Row{ID: "go.a.1", Text: "Say why.", Except: []answer.Exemption{{Paths: "zebra/**", Reason: "The yak owns it."}}}
	rows := []answer.Row{row}
	got := answer.Grouped{Groups: []answer.Group{
		{ID: "zebra", Rows: rows},
		{ID: "yak", Rows: []answer.Row{row}},
	}}
	maskGrouped(names, &got)
	ids := []string{got.Groups[0].ID, got.Groups[1].ID}
	if ids[0] == ids[1] || ids[1] != ids[0]+" (2)" {
		t.Errorf("the two ids are %q", ids)
	}
	hidden := format.MaskedName
	want := []answer.Exemption{{Paths: hidden + "/**", Reason: "The " + hidden + " owns it."}}
	for _, g := range got.Groups {
		if !slices.Equal(g.Rows[0].Except, want) {
			t.Errorf("group %q: %q, want %q", g.ID, g.Rows[0].Except, want)
		}
	}
}
