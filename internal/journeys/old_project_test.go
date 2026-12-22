package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven: a project left as
// gragas 0.1 wrote it, its pin, lock and state in YAML and a placed preset a
// person has since changed. check refuses the pin and prints the whole init
// line; with the three files taken out, that line sets the project up again
// and check reads it, and the preset is left as the person left it until
// preset is applied. Risk: a project moved on by a line that does not run, or
// that writes over a person's change unasked.
func TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "200"
	// a release with its rule files, which check reads, and with the bundle and
	// the plugins a preset is made from
	release := lintBook(t, env)
	maps.Copy(release, projectBook())
	source := releaseRepoOf(t, env, release)
	dir := projectRepoOf(t, map[string]string{}, pinLine("", `"format":1,"rulebook":"example","source":`+strconv.Quote(source)+`,"tags":["part:go"],"version":"1.0.0"`), "gate")
	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	hash := m[1]
	releasePin(t, dir, source, hash)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	ends(t, "preset --apply", run(t, dir, env, "preset", "--apply"), 0, "written")

	// the three files as the old form kept them, and a change of the person's
	old := map[string]string{
		"pin.yaml":   "rulebook: example\nsource: " + source + "\nversion: 1.0.0\ncontent_hash: " + hash + "\nparts: [go]\nformat: 3\n",
		"lock.yaml":  "rulebook: example\n",
		"state.yaml": "{}\n",
	}
	// state.json goes too: preset --apply wrote it, and no old project has one
	for _, name := range []string{"pin.json", "state.json"} {
		if err := os.Remove(filepath.Join(dir, ".gragas", name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range old {
		write(t, dir, filepath.Join(".gragas", name), body)
	}
	file := filepath.Join(dir, presetFile)
	made, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := string(made) + "# mine\n"
	filestest.WriteFile(t, file, []byte(changed))

	line := []string{"init", "--kind", "project", "--rulebook", "example", "--from", source, "--version", "1.0.0", "--content-hash", hash, "--parts", "go"}
	refused := run(t, dir, env, "check")
	ends(t, "check over a YAML pin", refused, 4, "take it out, and lock.yaml and state.yaml beside it")
	if said := strings.ReplaceAll(flat(refused.stdout+refused.stderr), "'", ""); !strings.Contains(said, "gragas "+strings.Join(line, " ")) {
		t.Fatalf("check printed no init line %q\n%s%s", line, refused.stdout, refused.stderr)
	}

	for name := range old {
		if err := os.Remove(filepath.Join(dir, ".gragas", name)); err != nil {
			t.Fatal(err)
		}
	}
	ends(t, "the printed line", run(t, dir, env, append(line, "--apply")...), 0, "4 files written")
	// init writes its own files alone: the placed preset is as the person left
	// it, check passes, and preset --check says which line is the person's
	ends(t, "check", run(t, dir, env, "check"), 0, "done")
	ends(t, "preset --check", run(t, dir, env, "preset", "--check"), 1, presetFile, "# mine")
	if got, err := os.ReadFile(file); err != nil || string(got) != changed {
		t.Errorf("the placed preset is %q, %v; want it as the person left it, %q", got, err, changed)
	}
}
