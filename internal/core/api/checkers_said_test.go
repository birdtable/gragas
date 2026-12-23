package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
)

// TestACheckerDeclarationsFindingSaysNoLogin: a declaration's value, word or
// key that a finding writes out has its login hidden. Risk: the report prints a
// credential a declaration holds.
func TestACheckerDeclarationsFindingSaysNoLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ line, says string }{
		"a list":              {"tool: [\"https://bob:zq@example.com/x\"]", "tool must be text"},
		"a word":              {"tool: \"https://bob:zq@example.com/x\"", "tool is "},
		"a key":               {"tool: lint-a\n\"https://bob:zq@example.com/x\": 1", "is not a field"},
		"a key written twice": {"tool: lint-a\n\"https://bob:zq@example.com/x\": 1\n\"https://bob:zq@example.com/x\": 2", "written again"},
		"a tag":               {"tool: !https://bob:zq@example.com/x lint-a", "is not read here"},
		"a path":              {"tool: lint-a\ntests: \"https://bob:zq@example.com/x\"", "must be a path below"},
		"a path spelt":        {"tool: lint-a\ntests: \"https://bob:zq@example.com/$x\"", "expression's characters"},
		"a pair in a list":    {`tool: ["fetch", "-u", "bob:zq1x"]`, "tool must be text"},
		"a pair in a mapping": {"tool: {password: zq1x}", "tool must be text"},
	} {
		w, root := checkersWorld(t, bookIdentity, map[string]string{
			"checkers/own-plugin/checker.yaml": "format: 3\nname: own-plugin\n" + c.line + "\npublisher: alex\n",
		})
		r, err := coreapi.LoadBookComposed(t.Context(), w.Ports(), root, format.Composed{})
		got := ""
		for _, f := range r.Findings {
			got += f.Msg + "\n"
		}
		if err != nil || !strings.Contains(got, c.says) || strings.Contains(got, "bob:zq") || strings.Contains(got, "zq1x") {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// TestACheckerDeclarationsFindingSaysAPatternAsItStands: the pattern
// @/** is written out in the finding on it, and a mapping with a word that may be
// an address with a secret is written out with that word hidden.
//
// Risk: a finding hides the ordinary value it is about, or says the secret.
func TestACheckerDeclarationsFindingSaysAPatternAsItStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tool, says string
		hides      bool
	}{
		"a pattern":          {`{pattern: "@/**"}`, "@/**", false},
		"a word of the pair": {`{list-mode: "lax", page: "https://example.com/x#zq1x"}`, "lax", true},
	} {
		w, root := checkersWorld(t, bookIdentity, map[string]string{
			"checkers/own-plugin/checker.yaml": "format: 3\nname: own-plugin\ntool: " + c.tool + "\npublisher: alex\n",
		})
		r, err := coreapi.LoadBookComposed(t.Context(), w.Ports(), root, format.Composed{})
		got := ""
		for _, f := range r.Findings {
			got += f.Msg + "\n"
		}
		if err != nil || !strings.Contains(got, "tool must be text") || !strings.Contains(got, c.says) || strings.Contains(got, "zq1x") || strings.Contains(got, "not shown") != c.hides {
			t.Errorf("%s: the finding is %q, %v; want %q in it", name, got, err, c.says)
		}
	}
}
