package run_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// keeper is a change with two open lines, which holds what was kept of them.
type keeper struct {
	change
	lines []coreapi.OpenLine
	kept  []string
}

func (k *keeper) OpenLines() []coreapi.OpenLine { return k.lines }

func (k *keeper) CheckSkipField(field, value string) error {
	if field == coreapi.SkipUntil && value == "soon" {
		return errors.New("soon is no day")
	}
	return nil
}

// StillOpen has the line "covered" kept by an answer before it.
func (k *keeper) StillOpen(line coreapi.OpenLine) (coreapi.OpenLine, bool) {
	return line, line.Row != "covered"
}

func (k *keeper) Keep(line coreapi.OpenLine, until, reason, owner string) error {
	k.kept = append(k.kept, strings.Join([]string{line.Row, until, reason, owner}, "|"))
	return nil
}

// TestEachWeakerLineIsAskedAboutBeforeThePlan: follow, keep for good or keep
// to a day, one line at a time; no answer and the end of the input decide
// nothing, and nothing is asked where nobody can answer.
func TestEachWeakerLineIsAskedAboutBeforeThePlan(t *testing.T) {
	t.Parallel()
	lines := []coreapi.OpenLine{
		{Row: "one", File: "a.yaml", Span: "line 3", Pin: "pin.json", Rules: []string{"size.file.1"}},
		{Row: "two", File: "b.mjs", Pin: "pin.json", Rules: []string{"a", "b"}, Folders: []string{"web", "api"}},
		// an answer above covered it, so it takes no answer of its own
		{Row: "covered", Rules: []string{"a"}},
	}
	for name, c := range map[string]struct {
		answers, kept, said []string
		ask                 bool
	}{
		"follow": {
			answers: []string{"follow", "follow", "y"}, ask: true,
			said: []string{
				"take out line 3 of a.yaml yourself: gragas writes nothing into that file, and your line wins while it is there",
				"not asked: an answer above keeps a already",
				"take it out of b.mjs yourself: gragas writes nothing into that file, and your setting wins while it is there",
			},
		},
		"for good, with no reason, and to a day": {
			answers: []string{"keep", "", "date", "soon", "2027-03-01", "split next", "web-team", "y"}, ask: true,
			kept: []string{"one|||", "two|2027-03-01|split next|web-team"},
			said: []string{
				"keeping it for good adds a skip of size.file.1 to pin.json with no end: the whole rule is left out of this project, not only this value, and check lists the line on each run",
				"keeping it adds a skip of a and b to pin.json: to that day the whole rules are left out in web, api, not only this value",
				"soon is no day",
			},
		},
		"no answer, and a day with no owner": {
			answers: []string{"", "date", "2027-03-01", "why", "", "y"}, ask: true,
		},
		"the input ends": {answers: nil, ask: true},
		"nobody to ask":  {answers: []string{"keep", ""}},
	} {
		h := &host{answers: c.answers}
		k := &keeper{applied: coreapi.Outcome{Word: model.Done}, lines: lines}
		run.Run(context.Background(), h, plan(k, func(p *run.Plan) { p.Ask = c.ask }))
		if !slices.Equal(k.kept, c.kept) {
			t.Errorf("%s: kept %q, want %q", name, k.kept, c.kept)
		}
		for _, want := range c.said {
			if !slices.Contains(h.said, want) {
				t.Errorf("%s: said %q, without %q", name, h.said, want)
			}
		}
		if !c.ask && len(h.asked) != 0 {
			t.Errorf("%s: asked %q", name, h.asked)
		}
		if c.ask && len(h.answers) != 0 {
			t.Errorf("%s: answers left %q after %q", name, h.answers, h.asked)
		}
	}
}
