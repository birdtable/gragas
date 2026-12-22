package project_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheAgentIndexSaysLessAsItsSubjectsGrow: few subjects are a flat list, more
// have a heading a dimension, past the budget a dimension is one line, and past
// it again its totals alone, so the index stays within its budget.
func TestTheAgentIndexSaysLessAsItsSubjectsGrow(t *testing.T) {
	t.Parallel()
	subjects := func(n int) []model.IndexSubject {
		out := make([]model.IndexSubject, n)
		for i := range out {
			out[i] = model.IndexSubject{Dimension: "concern", Tag: fmt.Sprintf("concern:s%05d", i), Rules: 1, Unchecked: 1, Open: []string{fmt.Sprintf("a.b.%d: do it", i)}}
		}
		return out
	}
	for _, tc := range []struct {
		name      string
		n         int
		has, lack string
	}{
		{"few subjects are flat, with their rules", 2, "- concern:s00001: 1 not checked by a tool\n  - a.b.1: do it\n", "###"},
		{"more have a heading", 9, "### concern\n- concern:s00000: 1 not checked", "- concern: "},
		{"past half the budget the rules are counted only", 40, "- concern:s00039: 1 not checked", "a.b."},
		{"past the budget a dimension is a line", 150, "- concern: concern:s00000 1, concern:s00001 1", "###"},
		{"past it again, totals", 20000, "- concern: 20000 subjects\n", "s00000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := project.AgentIndex(subjects(tc.n), project.AgentIndexBudget)
			if len(got) > project.AgentIndexBudget || !strings.Contains(got, tc.has) || strings.Contains(got, tc.lack) {
				t.Errorf("%d subjects, %d bytes:\n%.600s", tc.n, len(got), got)
			}
		})
	}
}
