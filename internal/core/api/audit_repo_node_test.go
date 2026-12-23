package coreapi_test

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

func nodeAudit(t *testing.T) coreapi.RepoAudit {
	t.Helper()
	a := trackedAudit(t, map[string]string{"api/.nvmrc": "22\n", "web/Dockerfile": "FROM node:20\n", "a.txt": "x"}, nil)
	a.Rules = map[string]string{audit.KeyNodeMajor: "t.node"}
	return a
}

// TestTwoNodeMajorsAreAFindingOfTheProjectCheck: the check runs under the rule
// that binds its key, over the tracked files of every folder.
func TestTwoNodeMajorsAreAFindingOfTheProjectCheck(t *testing.T) {
	t.Parallel()
	got := coreapi.CheckRepo(context.Background(), nodeAudit(t))
	if len(got.Gate) != 1 || got.Gate[0].Kind != model.GateToolConfig || got.Gate[0].File != "web/Dockerfile" ||
		!strings.HasPrefix(got.Gate[0].Msg, "t.node (gragas node-major): ") {
		t.Errorf("findings = %+v, want one at web/Dockerfile under t.node", got.Gate)
	}
}

// TestNoRuleNoNodeCheck: with no rule on the key nothing is said of Node.
func TestNoRuleNoNodeCheck(t *testing.T) {
	t.Parallel()
	a := nodeAudit(t)
	a.Rules = rules()
	got := coreapi.CheckRepo(context.Background(), a)
	for _, f := range got.Findings {
		t.Errorf("finding %+v", f)
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Tool, audit.KeyNodeMajor) {
			t.Errorf("row %+v", n)
		}
	}
}

// TestAnExemptedFolderIsNotComparedAndSaysSo: two services meant to differ are
// an exemption of one, which a row names.
func TestAnExemptedFolderIsNotComparedAndSaysSo(t *testing.T) {
	t.Parallel()
	a := nodeAudit(t)
	a.Exempt = func(rule, file string) (string, bool) {
		return "2027-01-01", rule == "t.node" && strings.HasPrefix(file, "web/")
	}
	got := coreapi.CheckRepo(context.Background(), a)
	rows := ""
	for _, n := range got.NotChecked {
		rows += n.Tool + ": " + n.Why + "\n"
	}
	if len(got.Gate) != 0 || !strings.Contains(rows, "web/Dockerfile is exempt until 2027-01-01") {
		t.Errorf("findings = %+v, rows %q", got.Gate, rows)
	}
}

// TestNodeMajorNotMadeHaltsOnlyWhenBound: no git leaves the check unjudged
// under its rule, as the other checks are.
func TestNodeMajorNotMadeHaltsOnlyWhenBound(t *testing.T) {
	t.Parallel()
	got := coreapi.CheckRepo(context.Background(), coreapi.RepoAudit{NoGit: true, Rules: map[string]string{audit.KeyNodeMajor: "t.node"}})
	for _, n := range got.Unjudged {
		if n.Tool == "gragas node-major" && n.Bindings == 1 {
			return
		}
	}
	t.Errorf("unjudged = %+v, want gragas node-major with its one binding", got.Unjudged)
}
