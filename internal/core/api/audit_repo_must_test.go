package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// quietList is a list with one name that no file holds.
type quietList struct{}

func (quietList) Find(string) string   { return "" }
func (quietList) Mask(s string) string { return s }
func (quietList) Len() int             { return 1 }

// TestACheckAMustRuleBindsAndCouldNotMakeEndsNotReady: a script check with no
// folder to look in, and a tracked file the names check was too large to read,
// leave a must rule unjudged, so the run ends not ready and the row names it. Under a should or a
// may rule each stays a row.
// Risk: a rule nothing judged reads as one that holds.
func TestACheckAMustRuleBindsAndCouldNotMakeEndsNotReady(t *testing.T) {
	t.Parallel()
	noFolders := func(t *testing.T) coreapi.RepoAudit {
		t.Helper()
		a := scriptAsk(t)
		a.CheckFolders = nil
		return a
	}
	tooLarge := func(t *testing.T) coreapi.RepoAudit {
		t.Helper()
		a := trackedAudit(t, map[string]string{"big.txt": strings.Repeat("a", coreapi.MaxRead+1)}, nil)
		a.Names, a.Rules = quietList{}, map[string]string{audit.KeyNames: "t.names"}
		return a
	}
	for _, c := range []struct {
		name, key string
		ask       func(*testing.T) coreapi.RepoAudit
	}{
		{"no script folder", audit.KeyScripts, noFolders},
		{"a file too large for the names", audit.KeyNames, tooLarge},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := c.ask(t)
			if word := repoCheck(coreapi.CheckRepo(context.Background(), a)).Word(); word == model.NotReady {
				t.Errorf("with no must rule it ends %q", word)
			}
			a = c.ask(t)
			a.Must, a.MustRules = []string{c.key}, map[string][]model.RuleID{c.key: {"go.errors.2"}}
			p := repoCheck(coreapi.CheckRepo(context.Background(), a))
			if p.Word() != model.NotReady || len(p.Unjudged()) != 1 || p.Unjudged()[0].Tool != "gragas "+c.key ||
				!strings.HasSuffix(p.Unjudged()[0].Msg, "; not judged: go.errors.2") {
				t.Errorf("under a must rule it ends %q with %+v", p.Word(), p.Unjudged())
			}
		})
	}
}

// TestARuleNamedAsNotJudgedHidesAListedName: the row's end is masked with the
// rest of it, and the document's own reason names no rule.
// Planted failure: the ids are added after the names are hidden.
func TestARuleNamedAsNotJudgedHidesAListedName(t *testing.T) {
	t.Parallel()
	r := coreapi.CheckRepo(context.Background(), coreapi.RepoAudit{NoGit: true, Names: listOf(t, "zorbquux"),
		Rules: map[string]string{audit.KeyNames: "go.zorbquux.1"}, MustRules: map[string][]model.RuleID{audit.KeyNames: {"go.zorbquux.1"}}})
	if len(r.Unjudged) == 0 || !strings.HasSuffix(r.Unjudged[0].Msg, "; not judged: go.<name>.1") {
		t.Errorf("the rows are %+v, want the first to hide the name", r.Unjudged)
	}
	if len(r.NotChecked) == 0 || strings.Contains(r.NotChecked[0].Why, "not judged") {
		t.Errorf("the document's rows are %+v, want the reason alone", r.NotChecked)
	}
}
