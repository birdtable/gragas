package decision_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/decision"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the request the word hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which this test never reaches
	got         *model.NewDecisionRecord
}

func (s *session) DecisionNew(_ context.Context, _ kit.Cmd, r model.NewDecisionRecord) int {
	s.got = &r
	return 0
}

func (s *session) Exit(int) error { return nil }

func (s *session) DecisionGovern(context.Context, kit.Cmd, model.GovernRulebook) int { return 0 }

// TestDecisionNewKeepsEachRejectedOptionWhole: each flag lands in its field,
// and an option that holds a comma stays one option.
// Risk: an option is split at its comma, so the decision records two that
// nobody rejected.
func TestDecisionNewKeepsEachRejectedOptionWhole(t *testing.T) {
	t.Parallel()
	s := &session{}
	c := decision.New(s)
	c.SetArgs([]string{"new", "--slug", "a", "--title", "T", "--text", "W", "--rejected", "one, with why", "--rejected", "two"})
	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if g := s.got; g == nil || g.Slug != "a" || g.Title != "T" || g.Text != "W" || !slices.Equal(g.Rejected, []string{"one, with why", "two"}) {
		t.Errorf("decision new handed %+v", g)
	}
}
