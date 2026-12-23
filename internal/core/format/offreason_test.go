package format

import (
	"strings"
	"testing"
)

// TestABindingOffCarriesAReasonAndNoOtherDoes: a binding at severity off with
// a reason reads with no finding; one with none, one whose reason holds a
// control character, and one at error that gives a reason, are each a finding
// at the binding's line. Planted failure: the check dropped reads them with no
// finding.
// Risk: a hand-written rulebook that switches an entry off and says no why.
func TestABindingOffCarriesAReasonAndNoOtherDoes(t *testing.T) {
	t.Parallel()
	binding := func(sev, reason string) string {
		s := "    bindings:\n      - tool: lint-a\n        target: source\n        key: no-shadow\n        severity: " + sev + "\n"
		if reason != "" {
			s += "        reason: " + reason + "\n"
		}
		return s + "        rung: 1\n        run_point: commit\n"
	}
	for _, c := range []struct{ name, sev, reason, want string }{
		{"off with a reason", `"off"`, "the compiler holds it", ""},
		{"a bare off", `"off"`, "", "language/go/rules/errors.yaml:12: the binding of go.errors.1 at lint-a no-shadow is off with no reason"},
		{"off written plain", "off", "why", "language/go/rules/errors.yaml:12: the severity of the binding of go.errors.1 at lint-a no-shadow is off written plain"},
		{"a reason with a control character", `"off"`, `"why\u0007"`, "language/go/rules/errors.yaml:12: the reason of the binding of go.errors.1 at lint-a no-shadow holds a control character"},
		{"a reason at error", "error", "why", "language/go/rules/errors.yaml:12: the binding of go.errors.1 at lint-a no-shadow gives a reason at severity error"},
		{"misses on an off entry", `"off"`, "why\n        misses: a case", "language/go/rules/errors.yaml:12: the binding of go.errors.1 at lint-a no-shadow is off and says what it misses"},
		{"an empty misses", "error", "\"\"\n        misses: \"\"", "language/go/rules/errors.yaml:12: the binding of go.errors.1 at lint-a no-shadow has an empty misses"},
	} {
		got := loadWith(t, rule("go.errors.1", binding(c.sev, c.reason)), rule("go.layout.1", ""))
		switch {
		case c.want == "" && len(got.Findings) != 0:
			t.Errorf("%s: findings = %v, want none", c.name, got.Findings)
		case c.want != "" && (len(got.Findings) != 1 || !strings.HasPrefix(got.Findings[0].String(), c.want)):
			t.Errorf("%s: findings = %v, want one starting %q", c.name, got.Findings, c.want)
		}
	}
}
