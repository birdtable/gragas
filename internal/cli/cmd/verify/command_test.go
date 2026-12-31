package verify_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/verify"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session answers what verify asks of its run, and keeps how the run ended.
// Anything else it is asked for is a nil Session, so the test fails on it.
type session struct {
	kit.Session
	book     bool
	got      model.Verify
	err      error
	verified bool
	ended    kit.Ending
}

func (s *session) HoldsRulebook(context.Context) (bool, error) { return s.book, nil }

func (s *session) VerifyProject(context.Context) (model.Verify, error) {
	s.verified = true
	return s.got, s.err
}

func (*session) JSON() bool { return false }

func (s *session) End(e kit.Ending) int {
	s.ended = e
	return 0
}

func (*session) Exit(int) error { return nil }

func ran(t *testing.T, s *session) kit.Ending {
	t.Helper()
	c := verify.New(s)
	c.SetArgs([]string{})
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s.ended
}

// TestVerifyInARulebookNamesProveAndVerifiesNothing: in a folder that holds a
// rulebook, verify is refused, names gragas prove and asks nothing of the
// project. Risk: a rulebook's folder judged as a project. Planted failure: the
// command does not ask which folder it is in.
func TestVerifyInARulebookNamesProveAndVerifiesNothing(t *testing.T) {
	t.Parallel()
	s := &session{book: true}
	if e := ran(t, s); e.Word != model.Refused || e.Next != "gragas prove" || s.verified {
		t.Fatalf("ended %+v, verified = %t; want refused, naming gragas prove, nothing verified", e, s.verified)
	}
}

// TestVerifyCountsWhatWasNotCheckedBesideWhatHolds: the closing sentence counts
// each answer, the word is that of the worst, and the next line names the
// rule that doesn't hold. Risk: a rule nothing ran read as holding. Planted
// failure: the sentence counts every rule without a break as holding.
func TestVerifyCountsWhatWasNotCheckedBesideWhatHolds(t *testing.T) {
	t.Parallel()
	held := model.VerifyRule{Rule: "a", Answer: model.VerifyHolds}
	broken := model.VerifyRule{Rule: "b", Answer: model.VerifyNotHolding, Breaks: []model.VerifyBreak{{Tool: "lint", Setting: "no-x"}}}
	unrun := model.VerifyRule{Rule: "c", Answer: model.VerifyNotChecked, Why: "lint is not ready", Unrun: true}
	for name, c := range map[string]struct {
		rules      []model.VerifyRule
		word       model.Word
		what, next string
	}{
		"all hold":      {[]model.VerifyRule{held}, model.Done, "of 1 rule: 1 hold, 0 do not, 0 not checked", ""},
		"one not run":   {[]model.VerifyRule{held, unrun}, model.NotReady, "of 2 rules: 1 hold, 0 do not, 1 not checked", "gragas tools"},
		"one is broken": {[]model.VerifyRule{held, broken, unrun}, model.Findings, "of 3 rules: 1 hold, 1 do not, 1 not checked", "gragas explain b"},
		"no rule left":  {[]model.VerifyRule{}, model.Done, "nothing to verify: no rule that applies to this project is bound to a tool", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := ran(t, &session{got: model.Verify{Rules: c.rules}})
			if e.Word != c.word || e.What != c.what || e.Next != c.next {
				t.Errorf("ended %q, %q, next %q; want %q, %q, %q", e.Word, e.What, e.Next, c.word, c.what, c.next)
			}
		})
	}
}

// TestVerifyEndsBusyWhileAnotherRunWrites: a held lock ends busy, naming the
// line to type again. Risk: a wait read as a failure. Planted failure: notReady
// has no case for it.
func TestVerifyEndsBusyWhileAnotherRunWrites(t *testing.T) {
	t.Parallel()
	s := &session{err: fmt.Errorf("%w (held)", coreapi.ErrVerifyBusy)}
	if e := ran(t, s); e.Word != model.Busy || e.Next != "let it finish, then run this again: gragas verify" {
		t.Fatalf("ended %+v; want busy, naming the line to type again", e)
	}
}
