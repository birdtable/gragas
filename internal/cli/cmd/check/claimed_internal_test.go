package check

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheRunCountsAndListsItsClaims: the closing line counts the claimed rules
// apart, and the listing above it names them under a heading of their own.
// Planted failure: the claims are in neither, or are said among the exempt.
func TestTheRunCountsAndListsItsClaims(t *testing.T) {
	t.Parallel()
	p := model.ProjectCheck{Claimed: []string{"go.a.1: claimed by other x in . because why"}}
	if said := countsSaid(p); !strings.Contains(said, ", 0 exempt, ") || !strings.Contains(said, ", 1 rule claimed, not checked by gragas") {
		t.Errorf("the run counts %q", said)
	}
	var headings []string
	for _, b := range projectLead(p) {
		if h, ok := b.(model.Heading); ok {
			headings = append(headings, h.Text)
		}
	}
	if strings.Join(headings, "|") != "Claimed, not checked by gragas" {
		t.Errorf("the run heads its lists %q", headings)
	}
}
