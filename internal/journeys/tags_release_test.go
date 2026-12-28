package journeys

import (
	"path/filepath"
	"testing"
)

// TestTagsWritesTheLinterFilesOfAPartAndLeavesTheProjectsOwn: in a project that
// follows base alone on a built release, adding Go's tag places the release's
// file as the plan said, and removing it places what was there before, while
// the project's own linter file keeps its bytes throughout.
// Risk: a part is in the pin while the linter runs without its rules, or a
// change of tags rewrites a file a person wrote.
// Planted failure: the pin changes and the placed files do not.
func TestTagsWritesTheLinterFilesOfAPartAndLeavesTheProjectsOwn(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	dir := newFolder(t)
	const own = "version: \"2\"\nlinters:\n  enable: [wrapcheck]\n"
	write(t, dir, ".golangci.yml", own)
	ends(t, "init with base alone", run(t, dir, env, append(source.initArgs(built), "--apply")...), 0, "done")
	base, pin := read(t, dir, placedPreset), read(t, dir, filepath.Join(".gragas", "pin.json"))
	want := built.files[releasedPreset]
	if want == "" || want == base {
		t.Fatalf("release %s ships no %s that differs from the one base alone is placed", built.version, releasedPreset)
	}
	held := func(step, preset string) {
		t.Helper()
		if got := read(t, dir, placedPreset); got != preset {
			t.Errorf("%s: the placed file is\n%s\nwant\n%s", step, got, preset)
		}
		if got := read(t, dir, ".golangci.yml"); got != own {
			t.Errorf("%s: the project's own linter file is\n%s", step, got)
		}
	}
	ends(t, "tags add", run(t, dir, env, "tags", "add", "part:go"), 6, placedPreset, "nothing was changed")
	held("a dry run of tags add", base)
	ends(t, "tags add --apply", run(t, dir, env, "tags", "add", "part:go", "--apply"), 0, "done")
	held("tags add --apply", want)
	ends(t, "preset --check after tags add", run(t, dir, env, "preset", "--check"), 0, "done")
	ends(t, "tags remove", run(t, dir, env, "tags", "remove", "part:go"), 6, placedPreset, "nothing was changed")
	held("a dry run of tags remove", want)
	ends(t, "tags remove --apply", run(t, dir, env, "tags", "remove", "part:go", "--apply"), 0, "done")
	held("tags remove --apply", base)
	ends(t, "preset --check after tags remove", run(t, dir, env, "preset", "--check"), 0, "done")
	if got := read(t, dir, filepath.Join(".gragas", "pin.json")); got != pin {
		t.Errorf("add and remove left the pin %q, want %q", got, pin)
	}
}
