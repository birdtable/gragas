package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oldRecord is a project of the fixture book that still holds the record file
// name, as an earlier gragas wrote it. Its content is not one any reader takes.
func oldRecord(t *testing.T, name string) (string, map[string]string) {
	t.Helper()
	env := ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	if err := os.WriteFile(filepath.Join(dir, ".gragas", name), []byte("\tnot: [read\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, env
}

// refusedBeside runs args, which would start the record new beside old, and
// holds the refusal: it names old and nothing is written.
func refusedBeside(t *testing.T, dir string, env map[string]string, old, record string, args ...string) {
	t.Helper()
	ends(t, args[0]+" beside "+old, run(t, dir, env, args...), 5, ".gragas/"+old, "is not read any more")
	if _, err := os.Stat(filepath.Join(dir, ".gragas", record)); !os.IsNotExist(err) {
		t.Errorf("%s beside %s wrote %s (%v)", args[0], old, record, err)
	}
}

// TestAnOldWaiversFileIsNamedAndWaiveRefuses: check gives a finding for
// waivers.yaml, by its name alone, and waive writes no second record beside it.
// Risk: a project loses its waivers without a word.
func TestAnOldWaiversFileIsNamedAndWaiveRefuses(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "waivers.yaml")
	ends(t, "check --fail-on", run(t, dir, env, "check", "--fail-on", "unread-record"), 1,
		".gragas/waivers.yaml", "is not read any more", ".gragas/waivers.jsonl")
	refusedBeside(t, dir, env, "waivers.yaml", "waivers.jsonl", waiveArgs("2099-12-31", "--apply")...)
}

// TestAnOldBaselinesFileIsNamedAndBaselineRefuses: check gives a finding for
// baselines.yaml, and baseline writes no second record beside it.
// Risk: a project loses its baselines without a word.
func TestAnOldBaselinesFileIsNamedAndBaselineRefuses(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "baselines.yaml")
	ends(t, "check --fail-on", run(t, dir, env, "check", "--fail-on", "unread-record"), 1,
		".gragas/baselines.yaml", "is not read any more", ".gragas/baselines.json")
	refusedBeside(t, dir, env, "baselines.yaml", "baselines.json", baselineArgs("12", "--apply")...)
}

// TestAnOldStateFileIsNamedAsALeftover: state.yaml holds nothing a person
// wrote, so check names it in a row and gives no finding.
// Risk: the leftover stays unnamed, or fails a project's CI.
func TestAnOldStateFileIsNamedAsALeftover(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "state.yaml")
	ends(t, "check --fail-on", run(t, dir, env, "check", "--fail-on", "unread-record"), 0,
		".gragas/state.yaml", "is left over")
}

// TestAnOldManifestIsNamed: check gives a finding for each manifest.yaml, the
// root's and a package's, and explain of a path below one says so in place of
// answering with what is above it.
// Risk: a package's own parts and rules stop holding without a word.
func TestAnOldManifestIsNamed(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "manifest.yaml")
	below := filepath.Join(dir, "lib", ".gragas")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(below, "manifest.yaml"), []byte("\tnot: [read\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ends(t, "check --fail-on", run(t, dir, env, "check", "--fail-on", "unread-record"), 1,
		".gragas/manifest.yaml", "lib/.gragas/manifest.yaml", "is not read any more", "lib/.gragas/manifest.json")
	ends(t, "explain below a package", run(t, dir, env, "explain", "lib/main.go"), 4, "lib/.gragas/manifest.yaml", "is not read any more")
	ends(t, "explain below the root", run(t, dir, env, "explain", "main.go"), 4, ".gragas/manifest.yaml", "is not read any more")
}

// TestAFailOnThatNamesNoKindIsAUsageError: the run says which kinds there are
// and what to type, and nothing about its own closing.
// Risk: a typed flag ends in an error that reads as a fault of gragas.
func TestAFailOnThatNamesNoKindIsAUsageError(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	r := run(t, dir, env, "check", "--fail-on", "no-such-kind")
	ends(t, "check --fail-on no-such-kind", r, 2, `"no-such-kind"`, "which is no kind of finding", "unread-record", "gragas help check")
	if strings.Contains(flat(r.stdout+r.stderr), "could not say how it ended") {
		t.Errorf("the run speaks of its own closing:\n%s%s", r.stdout, r.stderr)
	}
}
