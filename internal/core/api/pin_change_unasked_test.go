package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// twoUses is what a plugin answers, with no line of change, where two uses of
// one linter set a setting differently.
func twoUses(rule string) plugin.NotDone {
	return plugin.NotDone{Rule: rule, What: "change-folder", Folders: []string{"a/b"}, Why: "one setting for every file"}
}

// TestInitRefusesNothingOverAnAnswerNoLineAsked: a pin with no line of change
// has no change that could not be made: the plan says the answer and init
// writes.
// Planted failure: the answer is taken as a line's, and the write is refused.
func TestInitRefusesNothingOverAnAnswerNoLineAsked(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	l.cannot, l.anyway = []plugin.NotDone{twoUses("std.errors.1")}, true
	l.f.Parts = []string{"base", "std"}
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	out := newProjectInit(t, l.w, root, l.f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
	}
	said := fmt.Sprintf("%+v", out.Plan.Sections)
	if !strings.Contains(said, "can't do change-folder of std.errors.1 in a/b") {
		t.Errorf("the plan does not say it: %s", said)
	}
	if strings.Contains(said, "can't give std.errors.1 another value") {
		t.Errorf("the plan takes it as a line's: %s", said)
	}
}

// TestCheckEndsNothingOverAnAnswerNoLineAsked: check lists the answer, judges
// the must rule all the same and is not ended by it.
// Planted failure: the rule is not judged, or the answer is not listed.
func TestCheckEndsNothingOverAnAnswerNoLineAsked(t *testing.T) {
	t.Parallel()
	p := placedProject{
		own: "d on\n", have: "d on\n", tags: `,"kind:cli"`, bundle: oneStandinRule(t),
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
				out := builtConf("d on\n")
				out.NotDone = []plugin.NotDone{twoUses("go.errors.1")}
				return out, nil
			}
			return p
		},
	}
	got, _, err := p.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if ended := got.Unjudged(); slices.ContainsFunc(ended, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "not checked at the pin's value") }) {
		t.Errorf("the run is ended over the answer: %+v", ended)
	}
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return strings.HasPrefix(n.Msg, "standin can't do change-folder of go.errors.1 in a/b")
	}) {
		t.Errorf("the answer is not listed: %+v", got.NotChecked)
	}
}
