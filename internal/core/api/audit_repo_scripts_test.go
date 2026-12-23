package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
)

func scriptAsk(t *testing.T) coreapi.RepoAudit {
	t.Helper()
	a := trackedAudit(t, map[string]string{".githooks/pre-push": "gate/used.sh\n", "gate/used.sh": "true\n", "gate/dead.sh": "true\n"}, nil)
	a.Rules = map[string]string{audit.KeyScripts: "t.called"}
	a.CheckFolders, a.TaskFiles, a.Today = []string{"gate"}, []string{"Taskfile.yml"}, "2026-06-01"
	return a
}

func TestAScriptNothingCallsIsAFindingOfTheProjectCheck(t *testing.T) {
	t.Parallel()
	got := coreapi.CheckRepo(context.Background(), scriptAsk(t))
	if !slices.ContainsFunc(got.Findings, func(f coreapi.ConfigFinding) bool { return f.File == "gate/dead.sh" && f.Rule == "t.called" }) || len(got.Findings) != 1 {
		t.Errorf("findings = %+v, want one at gate/dead.sh under t.called", got.Findings)
	}
}

func TestNoRuleNoScriptCheck(t *testing.T) {
	t.Parallel()
	a := scriptAsk(t)
	a.Rules = nil
	got := coreapi.CheckRepo(context.Background(), a)
	if len(got.Findings) != 0 || strings.Contains(raceRows(got), audit.KeyScripts) {
		t.Errorf("findings = %+v, rows %s", got.Findings, raceRows(got))
	}
}
