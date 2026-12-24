package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// refusedBook is a rulebook kept as tables that the store refuses, under a
// private list that matches a word of the refusal finding's entity.
func refusedBook(t *testing.T) (*porttest.World, model.ChangeAsk) {
	t.Helper()
	w, root := withdrawWorld(t, "")
	w.SeedStore(porttest.StoreSeed{Refuses: errors.New("rules.jsonl line 2")})
	for name, text := range map[string]string{"rulebook.json": coreapi.WholeRulebookRow(), "lang/go/rules/style.jsonl": "{}\n"} {
		if err := w.Ports().Writer.Replace(root, name, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	w.SeedOutside("/names", "tables\n")
	a := changeAsk(root, "gragas release")
	a.NamesFile = "/names"
	return w, a
}

// TestARefusedBookEndsAReleaseAndAWithdrawUnderANameThatMatches: a release
// and a withdraw of a rulebook the store refused end refused and write
// nothing, whatever the private list hides in the finding.
// Risk: the refusal is known by a word the mask rewrites, and the run plans
// from a rulebook with no rules.
func TestARefusedBookEndsAReleaseAndAWithdrawUnderANameThatMatches(t *testing.T) {
	t.Parallel()
	w, a := refusedBook(t)
	rep, err := coreapi.LoadBookNamed(t.Context(), w.Ports(), a.Root, a.NamesFile)
	if err != nil || !rep.Refused || len(rep.Findings) != 1 {
		t.Fatalf("the load of a refused rulebook answered %v, refused %v, %v", rep.Findings, rep.Refused, err)
	}
	if _, _, err := coreapi.Withdraw(t.Context(), w.Ports(), a, withdrawReq("1.0.0")); err == nil || !strings.Contains(err.Error(), "rules.jsonl line 2") {
		t.Errorf("withdraw of a refused rulebook ended %v", err)
	}
	if _, err := coreapi.ReleaseRecords(t.Context(), w.Ports(), a, coreapi.ReleasePlan{}); err == nil || !strings.Contains(err.Error(), "rules.jsonl line 2") {
		t.Errorf("the release records of a refused rulebook ended %v", err)
	}
	if got := read(t, w, a.Root, "withdrawn.yaml"); got != "" {
		t.Errorf("a refused run wrote %q", got)
	}
}
