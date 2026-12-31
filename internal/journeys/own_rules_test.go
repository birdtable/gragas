package journeys

import (
	"strings"
	"testing"
)

// TestARulebookMayHoldADraftAndAReplacesThatDoesNothing: a rule with no binding
// may leave out strength, status and origin, one with a binding may not, and
// validate says in one line that replaces has no effect in a rulebook.
//
// Risk: the folder of a project's own rules is refused as a rulebook.
func TestARulebookMayHoldADraftAndAReplacesThatDoesNothing(t *testing.T) {
	t.Parallel()
	const draft = `{"id":"go.errors.2","statement":"Name the caller.","tags":["go","go.errors"],"replaces":{"rule":"go.errors.1","reason":"ours says more"}}` + "\n"
	r := validateRun(t, rulebook(t, map[string]string{rulesFile: vRules + draft}), "200", "--apply")
	if r.code != 0 || !strings.Contains(r.stdout+r.stderr, "replaces go.errors.1, which has no effect in a rulebook") {
		t.Errorf("exit %d, want a clean run that says replaces does nothing\n%s%s", r.code, r.stdout, r.stderr)
	}

	const bound = `{"id":"go.errors.2","statement":"Name the caller.","tags":["go","go.errors"],"bindings":[{"tool":"golangci-lint","entry":"errcheck","rung":1,"run_point":"commit"}]}` + "\n"
	r = validateRun(t, rulebook(t, map[string]string{rulesFile: vRules + bound}), "200")
	if r.code == 0 {
		t.Errorf("a bound rule with no strength, status or origin passes\n%s%s", r.stdout, r.stderr)
	}
}
