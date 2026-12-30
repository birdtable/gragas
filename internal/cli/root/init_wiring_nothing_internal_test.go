package root

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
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

// inWorkflow is the CI line of a project whose CI is GitHub's.
func inWorkflow() []model.WiringLine {
	return []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci", Where: "a step of a job", Place: model.WiringPlace{File: ".github/workflows/gragas.yml"}}}
}

// TestAPlansCIIsSaidOnceAndNeverBesideADocument: what a plan with no wiring says
// of the project's CI is said below it, one time. A plan that says nothing of it
// adds nothing, and neither does a run that writes a document. Risk: a workflow
// printed twice, or prose written into the JSON of a run.
func TestAPlansCIIsSaidOnceAndNeverBesideADocument(t *testing.T) {
	t.Parallel()
	ci := func() model.ProjectWiring {
		return model.ProjectWiring{Lines: inWorkflow(), Files: []model.WiringFile{{File: ".github/workflows/gragas.yml", Text: "on:\n  merge_group:\n"}}}
	}
	s := &session{ci: ci}
	got := s.belowLines()
	want := []string{"  ci  gragas check --ci", "    goes in a step of a job", "Or save .github/workflows/gragas.yml whole:", "  | on:", "  |   merge_group:"}
	if len(got) != 6 || !slices.Equal(got[1:], want) {
		t.Errorf("the CI is said as %q, want a head and %q", got, want)
	}
	if again := s.belowLines(); len(again) != 0 {
		t.Errorf("the CI is said a second time: %q", again)
	}
	for name, s := range map[string]*session{
		"no plan":            {},
		"a plan with none":   {ci: func() model.ProjectWiring { return model.ProjectWiring{} }},
		"a run that is JSON": {ci: ci, json: true},
	} {
		if got := s.belowLines(); len(got) != 0 {
			t.Errorf("%s says %q, want nothing", name, got)
		}
	}
}

// TestAPlanSaysThatTheCILacksTheLineOnlyWhereItIsKnown: outright where the CI is
// GitHub's and each file of it was judged, and as a condition for any other. A
// CI that has the line is told of its step and its calls alone. Risk: a project
// whose CI gragas cannot read is told that it does not run the check.
func TestAPlanSaysThatTheCILacksTheLineOnlyWhereItIsKnown(t *testing.T) {
	t.Parallel()
	const known, condition = "No workflow here runs gragas check --ci so that its failing counts.", "Where your CI does not run gragas check --ci yet, "
	line := func(file string) []model.WiringLine {
		l := inWorkflow()
		l[0].Place.File = file
		return l
	}
	whole := []model.WiringFile{{File: ".github/workflows/gragas.yml", Text: "on:\n"}}
	for name, c := range map[string]struct {
		ci    model.ProjectWiring
		says  string
		whole bool
	}{
		"GitHub's, all judged": {model.ProjectWiring{Lines: inWorkflow(), Files: whole}, known, true},
		"with no whole file":   {model.ProjectWiring{Lines: inWorkflow()}, known, false},
		"one is not judged":    {model.ProjectWiring{Lines: inWorkflow(), Files: whole, Unjudged: []string{"a.yml: is no YAML"}}, condition, true},
		"GitLab's":             {model.ProjectWiring{Lines: line(".gitlab-ci.yml")}, condition, false},
		"none it knows":        {model.ProjectWiring{Lines: line("")}, condition, false},
		"a step to change":     {model.ProjectWiring{Spoiled: "in a.yml, change step 1"}, "For the line of your CI, do this alone:", false},
		"a call is left":       {model.ProjectWiring{Plain: []model.WiringPlain{{File: "a.yml", Line: 6}}}, "These files run check without --ci", false},
	} {
		got := (&session{ci: func() model.ProjectWiring { return c.ci }}).belowLines()
		if len(got) == 0 || !strings.HasPrefix(got[0], c.says) || strings.Contains(got[0], "take the workflow below it") != c.whole {
			t.Errorf("%s: %q, want a first line that begins %q and names a workflow below it: %v", name, got, c.says, c.whole)
		}
	}
}

// TestADocumentHoldsWhatThePlanSaysOfTheCI: under --json each part of it is in the
// document beside the lines asked for, which are a list though there are none, and
// a plan that says nothing of the CI and asks for no line has no document. Risk: a
// script never learns of the workflow the screen shows, or reads null for a list.
func TestADocumentHoldsWhatThePlanSaysOfTheCI(t *testing.T) {
	t.Parallel()
	lines, none := inWorkflow(), []model.WiringLine{}
	files := []model.WiringFile{{File: ".github/workflows/gragas.yml", Text: "on:\n", Instead: true}}
	plain := []model.WiringPlain{{File: "a.yml", Line: 6}}
	unjudged := []string{"a.yml: is no YAML"}
	for name, c := range map[string]struct {
		asked []model.WiringLine
		ci    model.ProjectWiring
		moved coreapi.AskedLines
		want  any
	}{
		"nothing":            {},
		"a line asked for":   {asked: lines, want: coreapi.AskedLines{Lines: lines}},
		"the CI's line":      {ci: model.ProjectWiring{Lines: lines}, want: coreapi.AskedLines{Lines: none, CILines: lines}},
		"a file":             {ci: model.ProjectWiring{Files: files}, want: coreapi.AskedLines{Lines: none, Files: files}},
		"a call":             {ci: model.ProjectWiring{Plain: plain}, want: coreapi.AskedLines{Lines: none, Plain: plain}},
		"one not judged":     {ci: model.ProjectWiring{Unjudged: unjudged}, want: coreapi.AskedLines{Lines: none, Unjudged: unjudged}},
		"a step to change":   {ci: model.ProjectWiring{Spoiled: "in a.yml"}, want: coreapi.AskedLines{Lines: none, Spoiled: "in a.yml"}},
		"a line that is new": {moved: coreapi.AskedLines{New: lines}, want: coreapi.AskedLines{Lines: none, New: lines}},
	} {
		s := &session{json: true}
		if s.holdAsked(c.asked, c.ci, c.moved); !reflect.DeepEqual(s.data, c.want) {
			t.Errorf("%s: the document is %+v, want %+v", name, s.data, c.want)
		}
	}
}
