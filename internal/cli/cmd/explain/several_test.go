package explain

import (
	"context"
	"slices"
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
	return model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.2", Asked: asked}, {Rule: "go.errors.3", Asked: "go.errors.3"}}}, nil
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
	if s.ending.What != "2 rules explained" {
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
