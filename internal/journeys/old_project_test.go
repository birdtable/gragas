package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven: a project left as
// gragas 0.1 wrote it, its pin, lock and state in YAML and a placed preset a
// person has since changed. Its pin names a tag that holds the rulebook's
// source and no bundle, and the same source has a newer built release. check
// refuses the pin and prints the whole init line, which names neither the old
// version nor its hash; with the three files taken out, that line is refused,
// for no lock holds the preset, and names it with the person's line, and
// nothing is written. With the preset moved away the same line, as printed,
// plans the built release, and the line that plan prints sets the project up
// on it: its preset is the release's, check reads the project, and the
// person's line is in the file they moved. Every line run is read from the
// program's output. Risk: a project moved on by a line that does not run, or
// that writes over a person's change unasked.
func TestAProjectWithAYAMLPinIsSetUpAgainByTheLineItIsGiven(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "200"
	book := newPlacingSource(t, env)
	const oldVersion, oldHash = "1.1.0", hashA
	gitIn(t, book.book, env, "tag", "-a", "-m", "the source at "+oldVersion, "v"+oldVersion)
	gitIn(t, book.bare, env, "fetch", "-q", book.book, "refs/tags/v"+oldVersion+":refs/tags/v"+oldVersion)
	built := book.release(t, "")
	placed := built.files[releasedPreset]
	if placed == "" {
		t.Fatalf("release %s ships no %s", built.version, releasedPreset)
	}

	// the three files as the old form kept them, and a change of the person's
	old := map[string]string{
		"pin.yaml":   "rulebook: " + built.name + "\nsource: " + book.bare + "\nversion: " + oldVersion + "\ncontent_hash: " + oldHash + "\nparts: [go]\nformat: 3\n",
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

	refused := run(t, dir, env, "check")
	ends(t, "check over a YAML pin", refused, 4, "take it out, and lock.yaml and state.yaml beside it")
	said := flat(refused.stdout + refused.stderr)
	if strings.Contains(said, oldVersion) || strings.Contains(said, oldHash) {
		t.Errorf("check says the old version or its hash\n%s%s", refused.stdout, refused.stderr)
	}
	printed, line := nextLine(t, run(t, dir, env, "check", "--json"))
	if !strings.Contains(said, printed) || line[0] != "init" {
		t.Fatalf("check printed no init line %q\n%s%s", printed, refused.stdout, refused.stderr)
	}
	for name := range old {
		if err := os.Remove(filepath.Join(dir, ".gragas", name)); err != nil {
			t.Fatal(err)
		}
	}

	before := filesBelow(t, dir)
	ends(t, "the printed line over the person's file", run(t, dir, env, append(slices.Clone(line), "--apply")...), 5, "refused", placedPreset, "gragas did not place it", "# mine")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Error("a refused init changed the project's files")
	}

	const moved = "mine.conf"
	if err := os.Rename(file, filepath.Join(dir, moved)); err != nil {
		t.Fatal(err)
	}
	ends(t, "the printed line", run(t, dir, env, line...), 6, "nothing was changed", "--version "+built.version)
	_, apply := nextLine(t, run(t, dir, env, append(slices.Clone(line), "--json")...))
	ends(t, "the line the plan prints", run(t, dir, env, apply...), 0, "done")
	onRelease(t, dir, built)
	if got := read(t, dir, placedPreset); got != placed {
		t.Errorf("init placed\n%s\nwant the release's\n%s", got, placed)
	}
	// no finding ends the check; it is not ready for golangci-lint, and the
	// tool the release holds no plugin for is named and ends nothing
	holdTiers(t, dir, "gate")
	r := run(t, dir, env, "check")
	ends(t, "check", r, 4, "golangci-lint: no reader is held for this tool",
		"container-lint: no reader of it is held and the release holds no plugin for it")
	if strings.Contains(flat(r.stdout), "Findings that end the check") {
		t.Errorf("check after init holds a finding that ends it:\n%s%s", r.stdout, r.stderr)
	}
	ends(t, "preset --check", run(t, dir, env, "preset", "--check"), 0, "none differs")
	if got := read(t, dir, moved); got != changed {
		t.Errorf("the moved file is\n%s\nwant it as the person left it\n%s", got, changed)
	}
}

// nextLine is the gragas line r, a run with --json, ends on: as printed, and
// as the words to run after the program's name.
func nextLine(t *testing.T, r result) (printed string, args []string) {
	t.Helper()
	var doc struct {
		Next string `json:"next"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("read the run's document: %v\n%s%s", err, r.stdout, r.stderr)
	}
	words := shellWords(doc.Next)
	if len(words) < 2 || words[0] != "gragas" {
		t.Fatalf("the run ends on no gragas line: %q", doc.Next)
	}
	return doc.Next, words[1:]
}
