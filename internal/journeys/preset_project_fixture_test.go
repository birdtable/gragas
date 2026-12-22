package journeys

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// lintBook is the files of a release a project pins, as a publisher keeps
// one: the bundle of a rulebook named example at 1.0.0, whose bindings of
// golangci-lint give a project a preset to make, the plugin that writes it
// (a project's preset is made from the plugins the release itself locks, not
// the project's own). A release holds no rule file, only its bundle and its
// plugins, at the root of its tree.
func lintBook(t *testing.T, env map[string]string) map[string]string {
	t.Helper()
	b := parentBundle(t)
	b = strings.ReplaceAll(b, `"name": "fixture-parent"`, `"name": "example"`)
	b = strings.ReplaceAll(b, `"version": "0.9.0"`, `"version": "1.0.0"`)
	// the pin names the part go, so the release has one, in a layer
	b = strings.Replace(b, `"layers": [],`, `"layers": [{"slug": "language", "name": "Language", "order": 1}],`, 1)
	b = strings.Replace(b, `"parts": []`, `"parts": [{"slug": "go", "name": "Go", "layer": "language", "order": 1}]`, 1)
	files := map[string]string{"bundle.json": b}
	// the plugins folder of a repository where the binary installed and
	// approved the stand-in is the folder a publisher's release holds: its
	// lock and the bundle the lock names
	seed := projectRepoOf(t, map[string]string{}, `{"format":1,"rulebook":"seed","source":"seed","tags":["part:go"]}`+"\n", "gate")
	servePresetsExtending(t, seed, func(args ...string) result { return run(t, seed, env, args...) }, true)
	folder := filepath.Join(seed, "plugins")
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(seed, p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(body)
		return nil
	})
	if err != nil {
		t.Fatalf("read the plugins the binary installed: %v", err)
	}
	if _, ok := files["plugins/lock.json"]; !ok {
		t.Fatalf("the binary's install left no plugins/lock.json: %v", slices.Sorted(maps.Keys(files)))
	}
	return files
}

// TestPresetInAProjectThatPinsACachedReleaseWritesChecksAndRefusesALink: the
// built binary over a project that pins release 1.0.0 of a local tagged
// repository, fetched into the releases cache, with the stand-in installed and
// approved as golangci-lint's plugin. preset --apply writes the plugin's file
// beside .gragas, a second apply has nothing to do and preset --check ends
// done; with a link planted at the file's name, an apply ends not done, writes
// nothing through the link and leaves what the link leads to as it was.
// Risk: a project preset written from a release that is not the pin's, or
// written through a link to a file outside the project.
func TestPresetInAProjectThatPinsACachedReleaseWritesChecksAndRefusesALink(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := releaseRepoOf(t, env, lintBook(t, env))
	dir := projectRepoOf(t, map[string]string{}, pinLine("", `"format":1,"rulebook":"example","source":`+strconv.Quote(source)+`,"tags":["part:go"],"version":"1.0.0"`), "gate")

	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	releasePin(t, dir, source, m[1])
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched", m[1])

	file := filepath.Join(dir, presetFile)
	// a dry run that has a file to write is declined, as every change's is
	ends(t, "preset without --apply", run(t, dir, env, "preset"), 6, presetFile)
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a dry run wrote the preset")
	}
	ends(t, "preset --apply", run(t, dir, env, "preset", "--apply"), 0, "written")
	made, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("the apply left no preset at the folder of .gragas: %v", err)
	}
	ends(t, "a second apply", run(t, dir, env, "preset", "--apply"), 0, "nothing to do")
	ends(t, "preset --check", run(t, dir, env, "preset", "--check"), 0, "none differs")

	outside := filepath.Join(t.TempDir(), "outside.conf")
	filestest.WriteFile(t, outside, []byte("outside\n"))
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, outside, file)
	// the apply is refused by name: the file it would write and that it is a
	// link, so a failure of the fixture or of the release cannot pass here
	r := run(t, dir, env, "preset", "--apply")
	said := flat(r.stdout + r.stderr)
	if r.code == 0 || !strings.Contains(said, presetFile) || !strings.Contains(said, "is a link") {
		t.Errorf("an apply over a link: exit %d, want it refused as a link naming %s\n%s%s", r.code, presetFile, r.stdout, r.stderr)
	}
	// and the link is still the link, not a file written over it
	if to, err := os.Readlink(file); err != nil || to != outside {
		t.Errorf("the link at %s leads to %q, %v after the apply; want it still a link to %s", presetFile, to, err, outside)
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "outside\n" {
		t.Errorf("what the link leads to is %q, %v; want it unchanged", got, err)
	}
	if string(made) == "" {
		t.Error("the preset the apply wrote was empty")
	}
}
