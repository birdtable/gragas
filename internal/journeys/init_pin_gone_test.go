package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitWithTheLockThereAndThePinGoneSaysWhichFileToBringBack: the built
// binary in a project that is set up, whose pin is gone while its lock stands.
// init, typed again as it was, names the pin as the file to bring back, and
// with it back check says what it said before. It approves a plugin, so it runs on a CI runner
// alone. Risk: a way on the screen that ends in a second refusal.
func TestInitWithTheLockThereAndThePinGoneSaysWhichFileToBringBack(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	setUp := append(source.initGoArgs(first), "--apply")
	ends(t, "init --apply", run(t, dir, env, setUp...), 0, "done")
	// What check says of this set-up, whatever it is, is what it says again with the pin back.
	before := run(t, dir, env, "check")
	pin := read(t, dir, ".gragas/pin.json")
	if err := os.Remove(filepath.Join(dir, ".gragas", "pin.json")); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, env, setUp...)
	said := flat(r.stdout + r.stderr)
	if r.code == 0 || !strings.Contains(said, "bring back .gragas/pin.json") {
		t.Fatalf("init with the pin gone: exit %d, want a refusal that says to bring back .gragas/pin.json\n%s%s", r.code, r.stdout, r.stderr)
	}

	write(t, dir, filepath.FromSlash(".gragas/pin.json"), pin)
	after := run(t, dir, env, "check")
	if after.code != before.code || after.stdout+after.stderr != before.stdout+before.stderr {
		t.Errorf("check with the pin back: exit %d, want exit %d and the text of before\n%s%s", after.code, before.code, after.stdout, after.stderr)
	}
}
