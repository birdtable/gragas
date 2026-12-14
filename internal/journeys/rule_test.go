package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheRuleCommandGoldens: gragas rule with no word shows the words that
// change a rule, at three widths. Each golden is new and is read by a person in
// the diff before it lands (tests.generated.5).
// Risk: the command a person reaches for to change a rule stops naming its
// words, or its help names a rule that can go away.
func TestTheRuleCommandGoldens(t *testing.T) {
	t.Parallel()
	for _, cols := range []string{"80", "60", "40"} {
		dir, env := t.TempDir(), ruleEnv(t)
		env["COLUMNS"] = cols
		r := run(t, dir, env, "rule")
		if r.code != 0 {
			t.Fatalf("%s columns: exit %d\n%s%s", cols, r.code, r.stdout, r.stderr)
		}
		for _, word := range []string{"new", "edit", "retire"} {
			if !strings.Contains(r.stdout, word) {
				t.Errorf("%s columns: the help does not name %q\n%s", cols, word, r.stdout)
			}
		}
		uitest.Golden(t, "rule-help-"+cols, transcript([]string{"rule"}, r))
	}
}
