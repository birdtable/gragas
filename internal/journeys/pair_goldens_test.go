package journeys

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// TestThePairAndOffEntryCommandsHaveGoldens: the commands that name a rule's
// pair, a value file or a reason an entry is off, each held whole, exit and both
// streams, by a golden: rule pair with its target, files and number, bind and
// rebind with --pair, --pair-path, --value-file and --off-reason. They run on
// the bind fixture in a plan, rule pair with --apply, so the pair is on disk
// for the plans after it. Risk: a command and its flags that show a person
// something with no golden to show it changes shape unseen.
func TestThePairAndOffEntryCommandsHaveGoldens(t *testing.T) {
	t.Parallel()
	dir, env := bindRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	for name, body := range map[string]string{
		"good.go":     "package good\n",
		"bad.go":      "package bad\n",
		"values.yaml": "enabled: true\n",
	} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
	}
	const at = "pairs/go.errors.2/1/good.go"
	runID := regexp.MustCompile(`, run [0-9a-f]{8,16}`)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"pair-rule-pair-80", []string{"rule", "pair", "go.errors.2", "--target", "source", "--good", "good.go", "--bad", "bad.go", "--number", "1", "--apply"}},
		{"pair-bind-off-80", []string{"bind", "go.errors.2", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
			"--severity", "off", "--off-reason", "the wrapping rule holds it", "--pair", "1", "--pair-path", at, "--rung", "1", "--run-point", "commit"}},
		{"pair-bind-value-file-80", []string{"bind", "go.errors.2", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
			"--value-file", "values.yaml", "--severity", "error", "--rung", "1", "--run-point", "commit"}},
		{"setup-bind", bindArgs("--apply")}, // the binding the two rebinds change, written and not held
		{"pair-rebind-off-80", []string{"rebind", "go.errors.2", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
			"--severity", "off", "--off-reason", "the wrapping rule holds it", "--pair", "1", "--pair-path", at}},
		{"pair-rebind-value-file-80", []string{"rebind", "go.errors.2", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
			"--value-file", "values.yaml"}},
	} {
		r := run(t, dir, env, tc.args...)
		if tc.name == "setup-bind" {
			continue
		}
		uitest.Golden(t, tc.name, runID.ReplaceAllString(scrub(transcript(tc.args, r), dir), ", run <run>"))
	}
}
