package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestARefusedRequestsLineGivesHelpWhereItsWordIsHidden: under a mask that
// hides the word a refusal's hint quotes, a line to type gives way to the
// command's help and advice keeps its own words; under one that hides another
// word, each hint stands as it was made.
//
// Risk: a person types <name>, or loses the advice with the name in it.
func TestARefusedRequestsLineGivesHelpWhereItsWordIsHidden(t *testing.T) {
	t.Parallel()
	waive := waiveReq()
	waive.Rule = "zorbquux"
	for name, c := range map[string]struct {
		made         func() error
		advice       bool
		hint, hidden string
	}{
		"a waiver's line": {func() error {
			_, err := project.Waive(nil, waive, waiveRules(), waiveToday)
			return err
		}, false, "gragas explain zorbquux", "gragas waive --help"},
	} {
		for word, want := range map[string]string{"zorbquux": c.hidden, "elsewhere": c.hint} {
			err := c.made()
			var got string
			var advice bool
			mask := func(s string) string { return strings.ReplaceAll(s, word, "<name>") }
			if r, ok := errors.AsType[*project.WaiveRefused](err); ok {
				r.Mask(mask)
				got, advice = r.Hint, r.Advice
			} else {
				t.Fatalf("control: %s: got %v, want a refused request", name, err)
			}
			if got != want || advice != c.advice {
				t.Errorf("%s, %s hidden: the hint is %q, advice %v; want %q, %v", name, word, got, advice, want, c.advice)
			}
		}
	}
}
