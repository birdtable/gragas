package journeys

import (
	"strings"
	"testing"
)

func offArgs(more ...string) []string {
	return append([]string{"bind", "go.errors.2", "--tool", "golangci-lint", "--target", "source", "--key", "errorlint",
		"--severity", "off", "--rung", "1", "--run-point", "commit"}, more...)
}

// TestABindingOffIsWrittenWithItsReasonAndABareOneIsRefused: bind --severity
// off with no --off-reason is refused (5) and writes nothing; with a reason, and
// no plugin to write golangci-lint's preset, the record is written with the
// off in quotes and its reason under it, the run ends not ready (4), and
// validate ends done. Risk: an entry switched off with no reason, or an off
// written plain, which YAML reads as false.
func TestABindingOffIsWrittenWithItsReasonAndABareOneIsRefused(t *testing.T) {
	t.Parallel()
	dir, env := bindRepo(t), ruleEnv(t)
	before := read(t, dir, "language/go/rules/errors.yaml")
	bare := run(t, dir, env, offArgs("--apply")...)
	if said := strings.Join(strings.Fields(bare.stdout+bare.stderr), " "); bare.code != 5 || !strings.Contains(said, "--off-reason") {
		t.Errorf("a bare off: exit %d, want refused (5) naming --off-reason\n%s%s", bare.code, bare.stdout, bare.stderr)
	}
	if read(t, dir, "language/go/rules/errors.yaml") != before {
		t.Fatal("a refused bind wrote the rules file")
	}
	const why = "the wrapping rule holds it"
	if r := run(t, dir, env, offArgs("--off-reason", why, "--apply")...); r.code != 4 || !strings.Contains(r.stdout, "not ready") {
		t.Fatalf("bind off: exit %d, want not ready (4)\n%s%s", r.code, r.stdout, r.stderr)
	}
	if rules := read(t, dir, "language/go/rules/errors.yaml"); !strings.Contains(rules, "        severity: \"off\"\n        reason: "+why+"\n") {
		t.Errorf("the binding is not written off with its reason:\n%s", rules)
	}
	if v := run(t, dir, env, "validate"); v.code != 0 {
		t.Fatalf("validate exit %d\n%s%s", v.code, v.stdout, v.stderr)
	}
}

// TestABindingOffIsRefusedWhenThePluginDoesNotNeedOffEntries: with the
// stand-in, whose manifest needs nothing, serving golangci-lint's preset, a
// bind at off is refused before anything is written, naming the plugin and
// the feature, since a plugin that cannot tell an entry off would write it
// on. Risk: an off sent to a plugin that reads it as the default severity.
func TestABindingOffIsRefusedWhenThePluginDoesNotNeedOffEntries(t *testing.T) {
	t.Parallel()
	dir, env := bindRepo(t), ruleEnv(t)
	servedBy(t, dir, env)
	before := read(t, dir, "language/go/rules/errors.yaml")
	r := run(t, dir, env, offArgs("--off-reason", "the wrapping rule holds it", "--apply")...)
	said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
	if r.code == 0 || r.code == 4 || !strings.Contains(said, "standin@1.0.0") || !strings.Contains(said, "off-entries") {
		t.Errorf("bind off with the stand-in: exit %d, want refused naming standin@1.0.0 and off-entries\n%s%s", r.code, r.stdout, r.stderr)
	}
	if read(t, dir, "language/go/rules/errors.yaml") != before {
		t.Error("a refused bind wrote the rules file")
	}
}
