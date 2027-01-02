package audit_test

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestAFlagTheShellPassesIsNotLost. Risk: a redirect, a substitution or a
// quoted "#" hides the flag from the reader while the tool still gets it.
func TestAFlagTheShellPassesIsNotLost(t *testing.T) {
	t.Parallel()
	ends := shippedProgramEnds(t)
	for name, c := range map[string]struct {
		text string
		want int
	}{
		"after a redirect":           {"scan dir . >out -i x", 1},
		"after 2>&1":                 {"scan dir . 2>&1 -i x", 1},
		"after &>":                   {"scan dir . &>out -i x", 1},
		"joined to a redirect":       {"scan dir -i>out", 1},
		"after a substitution":       {"scan dir $(pwd) -i x", 1},
		"after a piped substitution": {"scan dir $(cat f | head) -i x", 1},
		"after backticks":            {"scan dir `pwd` -i x", 1},
		"inside a substitution":      {`out="$(scan -i x)"`, 1},
		"after a quoted hash":        {`scan "#a" -i x`, 1},
		"after a quoted semicolon":   {`scan "a;b" -i x`, 1},
		"the next command":           {"scan dir && grep -i x", 0},
		"behind a lone &":            {"scan dir & grep -i x", 0},
		"a comment after a quote":    {`scan "a" # -i x`, 0},
		"after an escaped sign":      {`scan a\;b \| c\& -i x`, 1},
		"after an escaped quote":     {`scan "a\" #b" -i x`, 1},
		"a backslash in quotes":      {`scan 'a\' -i x`, 1},
		"an escaped flag":            {`scan \-i x`, 1},
		"an escape in its name":      {`s\can dir -i x`, 1},
		"a Windows path to it":       {statedLine(t, "flag-line-by-path.txt"), 1},
	} {
		if got := audit.FlagLines(c.text, "scan", []string{"-i"}, ends); len(got) != c.want {
			t.Errorf("%s: %v, want %d", name, got, c.want)
		}
	}
}

// shippedProgramEnds is program_ends of the words file the product ships.
func shippedProgramEnds(t *testing.T) []string {
	t.Helper()
	out, err := shippedList("program_ends")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// shippedList is a list of the words file the product ships.
func shippedList(key string) ([]string, error) {
	data, err := fs.ReadFile(os.DirFS("../../host/assets/audit"), "ci_words.json")
	if err != nil {
		return nil, err
	}
	v, err := ordered.ParseStrict(data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, fmt.Errorf("the words file is no mapping: %w", err)
	}
	var out []string
	for _, e := range doc.List(key) {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the words file lists no %s", key)
	}
	return out, nil
}

// statedLine is the one line testdata/name states.
func statedLine(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}
