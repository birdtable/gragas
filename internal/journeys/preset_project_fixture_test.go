package journeys

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// lintBook is projectBook with a second binding on its one rule, of
// golangci-lint, so a project that pins it has a preset to make.
func lintBook() map[string]string {
	book := projectBook()
	const rules = "language/go/rules/errors.yaml"
	book[rules] = strings.Replace(book[rules], "run_point: push}\n",
		"run_point: push}\n      - {tool: golangci-lint, target: source, key: errorlint, value: true, severity: error, rung: 1, run_point: commit}\n", 1)
	return withDigestList(book)
}

// withDigestList is book with its release/digests.txt, as a publisher's
// release writer leaves one: the header, the format and contract versions,
// and a line of each other file's digest and path, in byte order of path. A
// project's preset reads the release through the list, and a release that
// holds none ends not ready.
func withDigestList(book map[string]string) map[string]string {
	paths := make([]string, 0, len(book))
	for p := range book {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	list := "gragas-digests 1\nformat 3\ncontract 1.4\n"
	for _, p := range paths {
		sum := sha256.Sum256([]byte(book[p]))
		list += hex.EncodeToString(sum[:]) + "  " + p + "\n"
	}
	out := make(map[string]string, len(book)+1)
	for p, body := range book {
		out[p] = body
	}
	out["release/digests.txt"] = list
	return out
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
	source := releaseRepoOf(t, env, lintBook())
	dir := projectRepoOf(t, map[string]string{}, "rulebook: example\nsource: "+source+"\nparts: [go]\nformat: 2\nversion: 1.0.0\n", "gate")

	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	releasePin(t, dir, source, m[1])
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched", m[1])
	servedBy(t, dir, env)

	file := filepath.Join(dir, presetFile)
	ends(t, "preset without --apply", run(t, dir, env, "preset"), 0, presetFile)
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
	if r := run(t, dir, env, "preset", "--apply"); r.code == 0 {
		t.Errorf("an apply over a link: exit 0\n%s%s", r.stdout, r.stderr)
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "outside\n" {
		t.Errorf("what the link leads to is %q, %v; want it unchanged", got, err)
	}
	if string(made) == "" {
		t.Error("the preset the apply wrote was empty")
	}
}
