package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// Risk: the row of agent files that were not held says how to cure it, and the
// Next line of check says something else.
func TestARowOfUnheldAgentFilesCarriesTheStepThatCuresIt(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorblax\n"))
	if err != nil {
		t.Fatalf("the made-up list: %v", err)
	}
	folder := harnessesFrom{bundles: bundlesAt{is: pluginsAt{of: "book"}}}.missing(t.Context(), "/proj", "fixture")
	say := agentSay{names: names, line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil }}
	for name, c := range map[string]struct {
		err  error
		next string
	}{
		"a sentence": {folder, "run gragas plugin add <folder> in the folder of the rulebook the project pins"},
		"an approval of a listed name": {&apply.NotReadyError{Reason: "not approved", Hint: "gragas plugin approve zorblax@1.0.0"},
			"gragas plugin approve --from-lock"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := say.unchecked(model.ProjectCheck{}, model.CausePlugin, c.err).NotChecked
			if len(got) != 1 || got[0].Next != c.next || !strings.Contains(got[0].Msg, c.next) || strings.Contains(got[0].Msg, "zorblax") {
				t.Errorf("the row is %+v, want the next line %q, said in it", got, c.next)
			}
		})
	}
}

// Risk: a harness with no step to say, or with one that holds a listed name,
// ends check on a line that cures nothing, or on the name.
func TestARowOfUnheldAgentFilesWithNoStepToSayNamesThePluginList(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorblax\n"))
	if err != nil {
		t.Fatalf("the made-up list: %v", err)
	}
	for name, hint := range map[string]string{"no step": "", "a step with a listed name": "gragas plugin add zorblax"} {
		got := agentSay{names: names}.unchecked(model.ProjectCheck{}, model.CausePlugin, &apply.NotReadyError{Reason: "not ready", Hint: hint}).NotChecked
		if len(got) != 1 || got[0].Next != "gragas plugin list" || strings.Contains(got[0].Msg, "zorblax") || strings.Contains(got[0].Msg, "plugin add") {
			t.Errorf("%s: the row is %+v, want the list of plugins as its line and the step unsaid", name, got)
		}
	}
}
