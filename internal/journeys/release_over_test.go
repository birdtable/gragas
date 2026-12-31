package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// releasedParent is the parent stand-in with its one binding of wrapcheck where
// the releasable book's go.errors.1 tightens it: at config, with the same
// options. A binding at another target would be a conflict of the two.
func releasedParent(t *testing.T) map[string]string {
	t.Helper()
	files := parentFiles(t)
	const rules, was = "core/std/rules/errors.jsonl", `"target":"source","entry":"wrapcheck","value":true,"severity":"warning"`
	if strings.Count(files[rules], was) != 1 {
		t.Fatalf("%s no longer holds the binding the overlay tightens", rules)
	}
	files[rules] = strings.Replace(files[rules], was, `"target":"config","entry":"wrapcheck","value":true,"severity":"warning","options":{"ignorePackageGlobs":["example.com/*"],"ignoreSigs":[".Errorf("]}`, 1)
	return files
}

// overlayOf is the releasable book as an overlay of the parent released at
// source, held to hash, whose rule on wrapping an error tightens the parent's.
func overlayOf(t *testing.T, source, hash string) map[string]string {
	t.Helper()
	files := releasable(t)
	extend(t, files, source, hash)
	return files
}

// extend makes the releasable book files that overlay.
func extend(t *testing.T, files map[string]string, source, hash string) {
	t.Helper()
	for _, c := range []struct{ file, old, now string }{
		{"rulebook.json", `"kind": "base"`, `"kind": "overlay"`},
		{"rulebook.json", `  "imports": [`, "  \"extends\": [\n    {\n      \"content_hash\": \"" + hash + "\",\n      \"other_rulebook\": \"fixture-parent\",\n      \"source\": \"" + source + "\",\n      \"version\": \"0.9.0\"\n    }\n  ],\n  \"imports\": ["},
		{"language/go/rules/errors.jsonl", `"remedy":"Wrap the error with fmt.Errorf and %w."`, `"remedy":"Wrap the error with fmt.Errorf and %w.","tightens":"std.errors.1"`},
	} {
		if strings.Count(files[c.file], c.old) != 1 {
			t.Fatalf("%s does not hold %s once", c.file, c.old)
		}
		files[c.file] = strings.Replace(files[c.file], c.old, c.now, 1)
	}
}

// overParent makes the book of s an overlay of a parent released on this
// machine, so its release is one of an overlay.
func overParent(t *testing.T, s builtSource) {
	t.Helper()
	source, hash := parentRepo(t, s.env, releasedParent(t))
	files := map[string]string{}
	for _, name := range []string{"rulebook.json", "language/go/rules/errors.jsonl"} {
		files[name] = read(t, s.book, name)
	}
	extend(t, files, source, hash)
	put(t, s.book, files)
	commitAll(t, s.book, s.env)
}

// TestAnOverlayIsReleasedOverTheParentItsReleaseFetches: in an overlay whose
// parent the releases cache does not hold, release is not ready and names the
// parent and the fetch. release --apply fetches the parent and writes a release
// that says the chain, with the health numbers of the overlay alone in one file
// and those of the resolved chain in another. The plan over the fetched parent
// is held whole by a golden. Risk: a release that gives the parent's numbers as
// the overlay's own, or one made with the parent unread.
func TestAnOverlayIsReleasedOverTheParentItsReleaseFetches(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	dir := t.TempDir()
	book, out, second := filepath.Join(dir, "book"), filepath.Join(dir, "out"), filepath.Join(dir, "second")
	source, hash := parentRepo(t, env, releasedParent(t))
	put(t, book, overlayOf(t, source, hash))
	committedBook(t, book)
	put(t, filepath.Join(dir, "checkers"), map[string]string{ownBuilt: "a checker's compiled output\n"})
	for _, d := range []string{out, second} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plan := func(releases string) []string {
		return []string{"release", "--releases", releases, "--checkers", filepath.Join(dir, "checkers")}
	}

	ends(t, "release with the parent not fetched", run(t, book, env, plan(out)...), 4, "fixture-parent 0.9.0", "gragas fetch --apply")
	if cachedParent(t, env) {
		t.Fatal("a release without --apply fetched the parent")
	}

	ends(t, "release --apply", run(t, book, env, slices.Concat(plan(out), []string{"--apply"})...), 0, "done", "fixture-parent, then fixture-base", "the parent's release holds no history")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	files := folderFiles(t, filepath.Join(out, written[0].Name()))
	for name, marked := range map[string]bool{"health.json": false, "health-resolved.json": true} {
		if text, held := files[name]; !held || strings.Contains(text, `"resolved"`) != marked {
			t.Errorf("the release's %s: held %v, marked as the resolved chain's %v; want held and %v\n%s", name, held, !marked, marked, text)
		}
	}
	for name := range files {
		if strings.HasPrefix(name, "core/std/") {
			t.Errorf("the release holds %s, a file of its parent's", name)
		}
	}

	r := run(t, book, env, plan(second)...)
	shown := strings.ReplaceAll(releaseShown(plan(second), r, dir), source, "<parent>")
	uitest.Golden(t, "release-over-parent-plan-80", shown)
}
