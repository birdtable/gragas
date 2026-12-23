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

// TestAValueNotReadIsNeverQuoted: a declaration that names no major may hold
// anything, a login among it, so the row says where it is and never its text.
func TestAValueNotReadIsNeverQuoted(t *testing.T) {
	t.Parallel()
	const login = "ci:made-up@git.example"
	a := trackedAudit(t, map[string]string{
		"package.json": `{"devDependencies": {"@types/node": "git+https://` + login + `/t.git"}, "engines": {"node": {"a": "` + login + `"}}}`,
		".nvmrc":       "TOKEN=" + login + "\n",
		"Dockerfile":   "FROM made-up.example:5000/node:${V}\nFROM made-up.example/library/node:x\n",
		".github/workflows/ci.yml": "jobs:\n  a:\n    steps:\n      - uses: actions/setup-node@v4\n        with:\n          node-version: " + login +
			"\n      - uses: actions/setup-node@v4\n        with:\n          node-version-file: " + login + "\n",
	}, nil)
	a.Rules = map[string]string{audit.KeyNodeMajor: "t.node"}
	got := coreapi.CheckRepo(context.Background(), a)
	rows := 0
	for _, n := range got.NotChecked {
		if strings.Contains(n.Tool, audit.KeyNodeMajor) {
			rows++
		}
		if strings.Contains(n.Why, "made-up") {
			t.Errorf("row quotes the value: %q", n.Why)
		}
	}
	if rows < 7 {
		t.Errorf("%d node-major rows, want one for each declaration and one for the count", rows)
	}
}

// TestNoTrackedFileSaysTheNodeCheckTooWasNotMade: an empty list gives each
// bound check its row.
func TestNoTrackedFileSaysTheNodeCheckTooWasNotMade(t *testing.T) {
	t.Parallel()
	a := trackedAudit(t, map[string]string{}, nil)
	a.Rules = map[string]string{audit.KeyNodeMajor: "t.node"}
	got := coreapi.CheckRepo(context.Background(), a)
	for _, n := range got.NotChecked {
		if strings.Contains(n.Tool, audit.KeyNodeMajor) {
			return
		}
	}
	t.Errorf("rows = %+v, want one of node-major", got.NotChecked)
}

// TestNoTrackedFileEndsNotReadyWhereANodeOrRaceRuleBinds: with no file
// tracked, a bound node-major or go-race check ends the run not ready, as
// names, tracked files and counts do.
//
// Risk: a repository with nothing added reads as passing both.
func TestNoTrackedFileEndsNotReadyWhereANodeOrRaceRuleBinds(t *testing.T) {
	t.Parallel()
	for _, key := range []string{audit.KeyNodeMajor, audit.KeyRace} {
		a := trackedAudit(t, map[string]string{}, nil)
		a.Rules = map[string]string{key: "t.rule"}
		if p := repoCheck(coreapi.CheckRepo(t.Context(), a)); p.Word() != model.NotReady {
			t.Errorf("%s: ends %q with %+v; want not ready", key, p.Word(), p.NotChecked)
		}
	}
}
