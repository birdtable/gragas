package root

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestNothingIsSaidToBeAddedWhereTheProjectIsNotServed. Risk: an init that
// writes nothing still says which lines to add.
func TestNothingIsSaidToBeAddedWhereTheProjectIsNotServed(t *testing.T) {
	t.Parallel()
	for _, none := range []bool{true, false} {
		s := &session{below: &belowPlan{wiring: func() model.ProjectWiring { return model.ProjectWiring{} }, mask: func(v string) string { return v },
			none: func() bool { return none }}}
		if got := s.belowLines(); (len(got) == 0) != none {
			t.Errorf("nothing to add %v: %q", none, got)
		}
	}
}

// TestAPlansWorkflowIsSaidOnceAndNeverBesideADocument: a plan that gives a CI
// workflow, and no wiring, has it said whole below it, one time. A plan that
// gives none says nothing, and neither does a run that writes a document.
// Risk: a workflow printed twice, or prose written into the JSON of a run.
func TestAPlansWorkflowIsSaidOnceAndNeverBesideADocument(t *testing.T) {
	t.Parallel()
	text := func() string { return "on:\n  merge_group:\n" }
	s := &session{workflow: text}
	got := s.belowLines()
	if len(got) != 3 || !slices.Equal(got[1:], []string{"  | on:", "  |   merge_group:"}) {
		t.Errorf("the workflow is said as %q, want a line that says where it goes and the file's two lines", got)
	}
	if again := s.belowLines(); len(again) != 0 {
		t.Errorf("the workflow is said a second time: %q", again)
	}
	for name, s := range map[string]*session{
		"no plan":            {},
		"a plan with none":   {workflow: func() string { return "" }},
		"a run that is JSON": {workflow: text, json: true},
	} {
		if got := s.belowLines(); len(got) != 0 {
			t.Errorf("%s says %q, want nothing", name, got)
		}
	}
}
