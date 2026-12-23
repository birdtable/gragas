package rule_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/rule"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the request a word hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	gotNew      *model.NewStoredRule
	gotEdit     *model.EditStoredRule
	gotRetire   *model.RetireStoredRule
}

func (s *session) RuleNew(_ context.Context, _ kit.Cmd, r model.NewStoredRule) int {
	s.gotNew = &r
	return 0
}

func (s *session) RuleEdit(_ context.Context, _ kit.Cmd, r model.EditStoredRule) int {
	s.gotEdit = &r
	return 0
}

func (s *session) RulePromote(context.Context, kit.Cmd, model.PromoteStoredRule) int { return 0 }

func (s *session) RuleDemote(context.Context, kit.Cmd, model.DemoteStoredRule) int { return 0 }

func (s *session) RuleRetire(_ context.Context, _ kit.Cmd, r model.RetireStoredRule) int {
	s.gotRetire = &r
	return 0
}

func (s *session) Exit(int) error { return nil }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := rule.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestRuleNewHandsTheRunWhatWasGiven: each flag lands in its field.
// Risk: a flag wired to the wrong field, so the rule is made in another concern.
func TestRuleNewHandsTheRunWhatWasGiven(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must"); err != nil {
		t.Fatal(err)
	}
	if g := s.gotNew; g == nil || g.Part != "go" || g.Concern != "errors" || g.Statement != "Wrap errors." || g.Strength != model.Must {
		t.Errorf("rule new handed %+v", g)
	}
}

// TestRuleEditLeavesAFieldNotGivenAlone: a field not given is nil, so the run
// leaves it, and one given as an empty text is a pointer to it.
// Risk: an edit that gives only the strength empties the statement.
func TestRuleEditLeavesAFieldNotGivenAlone(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "edit", "go.errors.1", "--strength", "should"); err != nil {
		t.Fatal(err)
	}
	g := s.gotEdit
	if g == nil || g.ID != "go.errors.1" || g.Statement != nil || g.Strength == nil || *g.Strength != model.Should {
		t.Errorf("rule edit handed %+v", g)
	}
}

// TestRuleRetireNamesTheRuleAndWhatTakesItsPlace: the id is the argument and
// --replaced-by the rule that replaces it.
// Risk: the replacement lands as the rule retired.
func TestRuleRetireNamesTheRuleAndWhatTakesItsPlace(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "retire", "go.errors.1", "--replaced-by", "go.errors.2", "--reason", "no source holds"); err != nil {
		t.Fatal(err)
	}
	if g := s.gotRetire; g == nil || g.ID != "go.errors.1" || g.ReplacedBy != "go.errors.2" || g.Reason != "no source holds" {
		t.Errorf("rule retire handed %+v", g)
	}
}

// TestEveryRuleWordCarriesApply: each word has --apply, the only way a rule is
// written, and none of them writes without it.
// Risk: a word without the flag writes at once, or cannot be applied at all.
func TestEveryRuleWordCarriesApply(t *testing.T) {
	t.Parallel()
	for _, c := range rule.New(&session{}).Commands() {
		f := c.Flags().Lookup("apply")
		if f == nil || f.DefValue != "false" {
			t.Errorf("rule %s has no --apply that starts off", c.Name())
		}
	}
}
