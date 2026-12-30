package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
)

// TestACheckerDeclarationsFindingSaysNoLogin: a cell of a row that a finding
// would write out has its login hidden. Risk: the report prints a credential a
// declaration holds.
func TestACheckerDeclarationsFindingSaysNoLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ cells, says string }{
		"a list":              {`"tool":["https://bob:zq@example.com/x"]`, "a list or a mapping"},
		"a word":              {`"tool":"https://bob:zq@example.com/x"`, "a tool's name is"},
		"a pair in a list":    {`"tool":["fetch","-u","bob:zq1x"]`, "a list or a mapping"},
		"a pair in a mapping": {`"tool":{"password":"zq1x"}`, "a list or a mapping"},
		"a publisher":         {`"tool":"lint-a","publisher":["-u","bob:zq1x"]`, "a list or a mapping"},
		"a source":            {`"tool":"lint-a","from":{"password":"zq1x"}`, "a list or a mapping"},
	} {
		got, err := checkerRowSaid(t, c.cells)
		if err != nil || !strings.Contains(got, c.says) || strings.Contains(got, "bob:zq") || strings.Contains(got, "zq1x") {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// TestACheckerDeclarationsFindingSaysAPatternAsItStands: the pattern
// @/** is written out in the finding on it, and a word that may be an address
// with a secret is hidden.
//
// Risk: a finding hides the ordinary value it is about, or says the secret.
func TestACheckerDeclarationsFindingSaysAPatternAsItStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tool, says string
		hides      bool
	}{
		"a pattern":  {`@/**`, "@/**", false},
		"an address": {`https://example.com/x#zq1x`, "a tool's name is", true},
	} {
		got, err := checkerRowSaid(t, `"tool":"`+c.tool+`"`)
		if err != nil || !strings.Contains(got, c.says) || strings.Contains(got, "zq1x") || strings.Contains(got, "not shown") != c.hides {
			t.Errorf("%s: the finding is %q, %v; want %q in it", name, got, err, c.says)
		}
	}
}

// checkerRowSaid is what the findings on a rulebook say whose one row of
// checkers.jsonl has cells, with alex as its publisher where cells name none.
func checkerRowSaid(t *testing.T, cells string) (string, error) {
	t.Helper()
	if !strings.Contains(cells, `"publisher"`) {
		cells += `,"publisher":"alex"`
	}
	w, root := checkersTables(t, nil, map[string]string{
		"book/checkers.jsonl":           `{"name":"own-plugin",` + cells + "}\n",
		"book/checkers/own-plugin/x.sh": "exit 0\n",
	})
	r, err := coreapi.LoadBookComposed(t.Context(), w.Ports(), root, format.Composed{})
	got := ""
	for _, f := range r.Findings {
		got += f.Msg + "\n"
	}
	return got, err
}
