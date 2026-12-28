package explain

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// rulebook is a session in a rulebook whose first rule was asked by an old id.
type rulebook struct {
	kit.Session
	asked  []string
	ending kit.Ending
}

func (r *rulebook) HoldsRulebook(context.Context) (bool, error) { return true, nil }

func (r *rulebook) ExplainRule(_ context.Context, asked string, more ...string) (model.Explained, error) {
	r.asked = append([]string{asked}, more...)
	var rows []model.ExplainedRule
	for _, id := range r.asked {
		row := model.ExplainedRule{Rule: model.RuleID(id), Asked: id}
		if id == "go.errors.1" {
			row.Rule = "go.errors.2"
		}
		rows = append(rows, row)
	}
	return model.Explained{Rules: rows}, nil
}

func (r *rulebook) JSON() bool { return false }

func (r *rulebook) End(e kit.Ending) int {
	r.ending = e
	return 0
}

func (r *rulebook) Exit(int) error { return nil }

// TestSeveralIdsAreAskedInOneCall: the command takes more than two ids, asks
// for all of them at once, counts them, and says of an old id alone what it is
// now.
func TestSeveralIdsAreAskedInOneCall(t *testing.T) {
	t.Parallel()
	s := &rulebook{}
	cmd := New(s)
	ids := []string{"go.errors.1", "go.errors.3", "go.errors.3"}
	cmd.SetArgs(ids)
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.asked, ids) {
		t.Errorf("asked %q, want %q", s.asked, ids)
	}
	if s.ending.What != "3 rules explained" {
		t.Errorf("said %q", s.ending.What)
	}
	var notes []string
	for _, b := range s.ending.Lead {
		if n, ok := b.(model.Note); ok && n.Text != "bound to no tool entry" {
			notes = append(notes, n.Text)
		}
	}
	if want := []string{"go.errors.1 is now go.errors.2"}; !slices.Equal(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
}

// TestAWordThatIsNoRuleIDAmongIdsIsRefusedByName: where the first word is a
// rule id, another that is none refuses the call, and nothing is asked.
func TestAWordThatIsNoRuleIDAmongIdsIsRefusedByName(t *testing.T) {
	t.Parallel()
	s := &rulebook{}
	cmd := New(s)
	cmd.SetArgs([]string{"go.errors.1", "errcheck"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	err := cmd.ExecuteContext(t.Context())
	if err == nil || !strings.Contains(err.Error(), `"errcheck" is no rule id`) {
		t.Errorf("err = %v, want the word refused by name", err)
	}
	if s.asked != nil {
		t.Errorf("asked %q, want nothing", s.asked)
	}
}
