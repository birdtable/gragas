package journeys

import (
	"strings"
	"testing"
)

// The rules for a file follow the rule of every query: in a project that
// declares no kind, the answer is refused where the rulebook refuses, and with
// --hook it says the same, naming the file that takes the tag, and exits 0.
// Where the rulebook only warns, it is answered with the number of rules not
// decided. Risk: a hook that reads "no rule" where the rules were not decided.
func TestTheRulesForAFileOfAProjectWithNoKind(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	refusing := kindlessProject(t, "refuse", nil)
	for _, c := range []struct {
		dir   string
		code  int
		args  []string
		holds []string
	}{
		{refusing, 5, []string{"--file", "main.go"}, []string{"which rules apply is not known", ".gragas/pin.json"}},
		{refusing, 0, []string{"--file", "main.go", "--hook"}, []string{"which rules apply is not known", ".gragas/pin.json"}},
		{kindlessProject(t, "warn", nil), 0, []string{"--file", "main.go"}, []string{"1 rule could not be decided", ".gragas/pin.json"}},
	} {
		r := queryRun(t, c.dir, env, "", c.args...)
		said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
		if r.code != c.code {
			t.Errorf("%q: exit %d, want %d\n%s", c.args, r.code, c.code, said)
		}
		for _, h := range c.holds {
			if !strings.Contains(said, h) {
				t.Errorf("%q: the answer does not say %q\n%s", c.args, h, said)
			}
		}
	}
}
