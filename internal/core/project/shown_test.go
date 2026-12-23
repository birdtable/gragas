package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFindingSaysAFilesWordsEscaped: what a finding quotes of the lock, the
// settings, the exemptions and a manifest's part holds no bidi control.
func TestAFindingSaysAFilesWordsEscaped(t *testing.T) {
	t.Parallel()
	const word = "a\u202eb"
	manifested := func(t *testing.T) []project.Finding {
		t.Helper()
		w := porttest.NewWorld(t)
		files := monorepo()
		files["packages/api/.gragas/manifest.json"] = `{"format":1,"name":"api","parts":["` + word + `"]}` + "\n"
		w.Seed(repoDir, files)
		tree := w.Ports().Tree
		l, err := project.Load(t.Context(), tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
		if err != nil {
			t.Fatal(err)
		}
		s, err := project.ScopeOf(tree, l, names(), "packages/api/internal/a.go")
		if err != nil {
			return []project.Finding{{Msg: err.Error()}}
		}
		return s.Widened
	}
	for name, findings := range map[string]func(t *testing.T) []project.Finding{
		"the lock": func(t *testing.T) []project.Finding {
			t.Helper()
			data, err := project.WriteLockRecord(aLock())
			if err != nil {
				t.Fatal(err)
			}
			data = []byte(strings.NewReplacer("rules/a.yaml", word, lockSum("a"), "x").Replace(string(data)))
			return []project.Finding{lockRefused(t, data).Finding}
		},
		"the settings": func(*testing.T) []project.Finding {
			_, unknown, _ := project.ReadSettings([]byte(`{"` + word + `":1}` + "\n"))
			return unknown
		},
		"the exemptions": func(*testing.T) []project.Finding {
			twice := "  - {id: \"" + word + "\", rule: cli.exit.1, path: \".\", reason: r, owner: gate, expires: \"2027-03-31\"}\n"
			return check("exemptions:\n" + twice + twice).Findings
		},
		"a manifest's part": manifested,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said := strings.Join(strs(findings(t)), "\n")
			if !strings.Contains(said, "u202eb") || strings.Contains(said, word) {
				t.Errorf("said %q; want the word escaped", said)
			}
		})
	}
}
