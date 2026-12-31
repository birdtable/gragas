package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	testenv "github.com/birdtable/go-testkit"
)

// TestTheBindGoldens: what bind says of itself at each width, and of a full
// command line in a folder that holds no rulebook, which writes nothing.
//
// Risk: a flag of bind changes or goes and no golden shows it.
func TestTheBindGoldens(t *testing.T) {
	t.Parallel()
	for _, cols := range []string{"80", "60", "40"} {
		env := ruleEnv(t)
		env["COLUMNS"] = cols
		r := run(t, testenv.TempDir(t), env, "bind", "--help")
		if r.code != 0 || !strings.Contains(r.stdout, "--run-point") {
			t.Fatalf("%s columns: exit %d\n%s%s", cols, r.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, "bind-help-"+cols, transcript([]string{"bind", "--help"}, r))
	}
	args := []string{"bind", "base.general.1", "ruff", "E1", "--target", "source", "--severity", "error", "--rung", "1", "--run-point", "commit",
		"--option", "max=1", "--pair", "1", "--pair-path", "a.py", "--apply"}
	pairs := []string{"bind", "base.general.1", "ruff", "E1", "--rung", "1", "--run-point", "commit", "--bad", "bad.py", "--good", "good.py"}
	value := []string{"bind", "base.general.1", "ruff", "E1", "--rung", "1", "--run-point", "commit", "--value", "7"}
	noTool := []string{"bind", "base.general.1", "reviewer", "Is the name apt?", "--target", "prose", "--severity", "error", "--rung", "6", "--run-point", "review",
		"--no-tool", "Only a person can say."}
	for name, line := range map[string][]string{"bind-no-rulebook-80": args, "bind-pairs-no-rulebook-80": pairs, "bind-value-no-rulebook-80": value, "bind-no-tool-no-rulebook-80": noTool} {
		env := ruleEnv(t)
		env["COLUMNS"] = "80"
		r := run(t, testenv.TempDir(t), env, line...)
		if r.code == 0 {
			t.Errorf("%v ran with no rulebook\n%s%s", line, r.stdout, r.stderr)
		}
		uitest.Golden(t, name, transcript(line, r))
	}
}
