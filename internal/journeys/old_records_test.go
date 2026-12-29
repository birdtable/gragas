package journeys

import (
	"os"
	"path/filepath"
	"testing"
)

// oldRecord is a project of the fixture book that still holds the record file
// name, as an earlier gragas wrote it. Its content is not one any reader takes.
func oldRecord(t *testing.T, name string) (string, map[string]string) {
	t.Helper()
	env := ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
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

// TestAWaiversFileIsNamedAndWaiveWritesThePin: check gives a finding for a
// waivers file of either name, by its name alone, and waive writes its skip in
// the pin and leaves the file.
// Risk: a project loses its waivers without a word.
func TestAWaiversFileIsNamedAndWaiveWritesThePin(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"waivers.jsonl", "waivers.yaml"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, env := oldRecord(t, name)
			file := filepath.Join(".gragas", name)
			// a line of skip at a path the project does not have is a finding
			legacy := filepath.Join(dir, "internal", "legacy")
			if err := os.MkdirAll(legacy, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacy, "a.go"), []byte("package legacy\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			was := read(t, dir, file)
			says := []string{".gragas/" + name + " is not read", "a line of skip in .gragas/pin.json"}
			ends(t, "check", run(t, dir, env, "check"), 0, says...)
			ends(t, "waive beside "+name, run(t, dir, env, waiveArgs("2099-12-31", "--apply")...), 0, "is written in the pin")
			if now := read(t, dir, file); now != was {
				t.Errorf("waive changed %s:\n%s", name, now)
			}
			ends(t, "check after waive", run(t, dir, env, "check"), 0, says...)
		})
	}
}

// TestAnOldBaselinesFileIsNamedAndBaselineRefuses: check gives a finding for
// baselines.yaml, and baseline writes no second record beside it.
// Risk: a project loses its baselines without a word.
func TestAnOldBaselinesFileIsNamedAndBaselineRefuses(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "baselines.yaml")
	ends(t, "check", run(t, dir, env, "check"), 0,
		".gragas/baselines.yaml", "is not read any more", ".gragas/baselines.json")
	refusedBeside(t, dir, env, "baselines.yaml", "baselines.json", baselineArgs("12", "--apply")...)
}

// TestAnOldStateFileIsNamedAsALeftover: state.yaml holds nothing a person
// wrote, so check names it in a row and gives no finding.
// Risk: the leftover stays unnamed, or fails a project's CI.
func TestAnOldStateFileIsNamedAsALeftover(t *testing.T) {
	t.Parallel()
	dir, env := oldRecord(t, "state.yaml")
	ends(t, "check", run(t, dir, env, "check"), 0,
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
	ends(t, "check", run(t, dir, env, "check"), 0,
		".gragas/manifest.yaml", "lib/.gragas/manifest.yaml", "is not read any more", "lib/.gragas/manifest.json")
	ends(t, "explain below a package", run(t, dir, env, "explain", "lib/main.go"), 4, "lib/.gragas/manifest.yaml", "is not read any more")
	ends(t, "explain below the root", run(t, dir, env, "explain", "main.go"), 4, ".gragas/manifest.yaml", "is not read any more")
}
