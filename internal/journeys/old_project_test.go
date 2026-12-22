package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven: a project left as
// gragas 0.1 wrote it, its pin, lock and state in YAML and a placed preset a
// person has since changed. check refuses the pin and prints the whole init
// line; with the three files taken out, that line is refused, for no lock
// holds the preset, and names it with the person's line, and nothing is
// written. With the preset moved away the same line sets the project up, its
// preset is the release's, check reads the project, and the person's line is
// in the file they moved. Risk: a project moved on by a line that does not
// run, or that writes over a person's change unasked.
func TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "200"
	built := newBuiltSource(t, env, true).release(t, "")
	placed := built.files[releasedPreset]
	if placed == "" {
		t.Fatalf("release %s ships no %s", built.version, releasedPreset)
	}
	// check reads the rule files, which gragas release does not write yet
	rules := projectBook()
	rules["rulebook.yaml"] = strings.NewReplacer("name: example\n", "name: "+built.name+"\n", "version: 1.0.0\n", "version: "+built.version+"\n").Replace(rules["rulebook.yaml"])
	files := maps.Clone(built.files)
	maps.Copy(files, rules)
	source, hash := releaseRepoOf(t, env, files), fingerprintOf(t, files)
	gitIn(t, source, env, "tag", "-a", "-m", "release\n\nfingerprint: "+hash, "v"+built.version, "v1.0.0^{commit}")

	// the three files as the old form kept them, and a change of the person's
	old := map[string]string{
		"pin.yaml":   "rulebook: " + built.name + "\nsource: " + source + "\nversion: " + built.version + "\ncontent_hash: " + hash + "\nparts: [go]\nformat: 3\n",
		"lock.yaml":  "rulebook: " + built.name + "\n",
		"state.yaml": "{}\n",
	}
	dir := projectRepoOf(t, map[string]string{}, "", "gate")
	if err := os.Remove(filepath.Join(dir, ".gragas", "pin.json")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, filepath.FromSlash(placedPreset))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range old {
		write(t, dir, filepath.Join(".gragas", name), body)
	}
	changed := placed + "# mine\n"
	write(t, dir, placedPreset, changed)

	line := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source, "--version", built.version, "--content-hash", hash, "--parts", "go"}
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

	before := filesBelow(t, dir)
	ends(t, "the printed line over the person's file", run(t, dir, env, append(line, "--apply")...), 5, "refused", placedPreset, "gragas did not place it", "# mine")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Error("a refused init changed the project's files")
	}

	const moved = "mine.conf"
	if err := os.Rename(file, filepath.Join(dir, moved)); err != nil {
		t.Fatal(err)
	}
	ends(t, "the printed line", run(t, dir, env, append(line, "--apply")...), 0, "done")
	if got := read(t, dir, placedPreset); got != placed {
		t.Errorf("init placed\n%s\nwant the release's\n%s", got, placed)
	}
	ends(t, "check", run(t, dir, env, "check"), 0, "done")
	ends(t, "preset --check", run(t, dir, env, "preset", "--check"), 0, "none differs")
	if got := read(t, dir, moved); got != changed {
		t.Errorf("the moved file is\n%s\nwant it as the person left it\n%s", got, changed)
	}
}
