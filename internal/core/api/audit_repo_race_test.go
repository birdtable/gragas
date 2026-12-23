package coreapi_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

func raceAudit(t *testing.T, more map[string]string) coreapi.RepoAudit {
	t.Helper()
	files := map[string]string{"a/run.go": "package a\n\nfunc f() { go f() }\n", "a.txt": "x"}
	maps.Copy(files, more)
	a := trackedAudit(t, files, nil)
	a.Rules = map[string]string{audit.KeyRace: "t.race"}
	a.TasksRead = true
	return a
}

func raceRows(got coreapi.RepoFindings) string {
	rows := ""
	for _, n := range got.NotChecked {
		rows += n.Tool + ": " + n.Why + "\n"
	}
	return rows
}

// TestAGoroutineWithNoRaceRunIsAFindingOfTheProjectCheck: the check runs under
// the rule that binds its key.
func TestAGoroutineWithNoRaceRunIsAFindingOfTheProjectCheck(t *testing.T) {
	t.Parallel()
	got := coreapi.CheckRepo(context.Background(), raceAudit(t, map[string]string{
		"a/run_test.go": "package a\nfunc g() { go g() }\n", "vendor/v/v.go": "package v\nfunc g() { go g() }\n",
	}))
	if len(got.Gate) != 1 || got.Gate[0].Kind != model.GateToolConfig || got.Gate[0].File != "a/run.go" ||
		!strings.HasPrefix(got.Gate[0].Msg, "t.race (gragas go-race): ") {
		t.Errorf("findings = %+v, want one at a/run.go under t.race", got.Gate)
	}
}

// TestNoRaceFindingWhereTheRunnerIsNotReadOrAnotherFileRacesIt: a race run
// outside the tiers, or a task runner that was not read, is a row.
func TestNoRaceFindingWhereTheRunnerIsNotReadOrAnotherFileRacesIt(t *testing.T) {
	t.Parallel()
	ci := raceAudit(t, map[string]string{".github/workflows/ci.yml": "run: go test -race ./...\n"})
	unread := raceAudit(t, nil)
	unread.TasksRead = false
	for want, a := range map[string]coreapi.RepoAudit{".github/workflows/ci.yml": ci, "was not read": unread} {
		got := coreapi.CheckRepo(context.Background(), a)
		if len(got.Gate) != 0 || !strings.Contains(raceRows(got), want) {
			t.Errorf("findings = %+v, rows %q, want a row naming %q", got.Gate, raceRows(got), want)
		}
	}
}

// TestNoRuleNoRaceCheck, TestAnExemptedGoFileIsNotReadAndSaysSo and the empty
// list: the check is silent unbound and names what it left out.
func TestNoRuleNoRaceCheck(t *testing.T) {
	t.Parallel()
	a := raceAudit(t, nil)
	a.Rules = rules()
	got := coreapi.CheckRepo(context.Background(), a)
	if len(got.Findings) != 0 || strings.Contains(raceRows(got), audit.KeyRace) {
		t.Errorf("findings = %+v, rows %q", got.Findings, raceRows(got))
	}
}

func TestAnExemptedGoFileIsNotReadForRaceAndSaysSo(t *testing.T) {
	t.Parallel()
	a := raceAudit(t, nil)
	a.Exempt = func(rule, file string) (string, bool) { return "2027-01-01", rule == "t.race" && file == "a/run.go" }
	got := coreapi.CheckRepo(context.Background(), a)
	if len(got.Gate) != 0 || !strings.Contains(raceRows(got), "a/run.go is exempt until 2027-01-01") {
		t.Errorf("findings = %+v, rows %q", got.Gate, raceRows(got))
	}
}
