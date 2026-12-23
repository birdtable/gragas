package coreapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleCommandShowsNoLoginWithNoNamesList: the rows and the entry of a
// rule's plan say no login; what is written keeps the words.
//
// Risk: a password in a statement is printed.
func TestARuleCommandShowsNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq12pw@host.example/x"
	w, p, root := ruleStoreWorld(t, ruleLineA)
	plan, err := coreapi.PlanRuleNew(context.Background(), p, model.ChangeAsk{Root: root}, "me@example.org", barred, model.NewStoredRule{Part: "go", Concern: "style", Statement: "Clone " + login, Strength: model.Must})
	ruleApplied(t, p, root, plan, err)
	if shown := strings.Join(plan.Shown, "\n"); strings.Contains(shown, "zq12pw") {
		t.Errorf("the plan shows the login:\n%s", shown)
	}
	if rules, _ := w.File(root, "rules.jsonl"); !strings.Contains(rules, login) {
		t.Errorf("the rule is not written as given:\n%s", rules)
	}
}

// TestAWithdrawShowsNoLoginWithNoNamesList: the plan's reason and the line to
// type say no login, and a line that would lose a word gives way to the help.
//
// Risk: a password in a reason is printed, or a person is told to type a line
// with a hidden word in it.
func TestAWithdrawShowsNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq12pw@host.example/x"
	w, root := withdrawWorld(t, "")
	c, ref := withdraw(t, w, changeAsk(root, "gragas withdraw"), model.WithdrawRelease{Release: "1.0.0", Reason: "it was read from " + login})
	if ref != nil {
		t.Fatalf("refused: %+v", ref)
	}
	shown, ok := c.Preview(t.Context())
	if !ok {
		t.Fatalf("no preview: %+v", shown)
	}
	for _, s := range shown.Plan.Sections {
		lines := s.Lines
		if s.Shown != nil {
			lines = s.Shown.Lines
		}
		if strings.Contains(fmt.Sprint(lines), "zq12pw") {
			t.Errorf("the plan shows the login: %q", lines)
		}
	}
	_, ref = withdraw(t, w, changeAsk(root, "gragas withdraw"), model.WithdrawRelease{Release: login, Reason: " "})
	if ref == nil || ref.Hint() != "gragas withdraw --help" {
		t.Errorf("the refusal is %+v; want the help as the line to type", ref)
	}
}

// TestAWithdrawnListThatCannotBeReadSaysNoLogin: its refusal says no login of
// a key it quotes.
//
// Risk: a password in a list's key is printed.
func TestAWithdrawnListThatCannotBeReadSaysNoLogin(t *testing.T) {
	t.Parallel()
	w, root := withdrawWorld(t, "format: 1\n\"someone:zq12pw@host.example\": 1\n\"someone:zq12pw@host.example\": 2\n")
	_, ref := withdraw(t, w, changeAsk(root, "gragas withdraw"), withdrawReq("1.0.0"))
	if ref == nil || strings.Contains(ref.Observed(), "zq12pw") || !strings.Contains(ref.Observed(), "withdrawn.yaml") {
		t.Errorf("the refusal is %+v", ref)
	}
}
