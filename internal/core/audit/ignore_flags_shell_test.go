package audit_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAFlagTheShellPassesIsNotLost. Risk: a redirect, a substitution or a
// quoted "#" hides the flag from the reader while the tool still gets it.
func TestAFlagTheShellPassesIsNotLost(t *testing.T) {
	t.Parallel()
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
		"a Windows path to it":       {`.tools\bin\scan.exe -i x`, 1},
	} {
		if got := audit.FlagLines(c.text, "scan", []string{"-i"}); len(got) != c.want {
			t.Errorf("%s: %v, want %d", name, got, c.want)
		}
	}
}
