package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// builtRelease is one release of the base fixture as gragas release wrote it
// and gragas release tag tagged it.
type builtRelease struct {
	name, version, fingerprint, folder string
	files                              map[string]string
}

// builtSource is a rulebook's work tree and the bare repository its tags are
// published to, as a pin's source spells it.
type builtSource struct {
	book, bare string
	env        map[string]string
	// added are files put into each release folder before it is tagged, by
	// their path in it: what a release may hold and gragas release does not
	// write.
	added map[string]string
}

// newBuiltSource is the base fixture in a repository of its own, and a bare
// clone of it that holds no tag yet.
func newBuiltSource(t *testing.T, env map[string]string) builtSource {
	t.Helper()
	return builtSourceOf(t, env, releasable(t))
}

// builtSourceOf is newBuiltSource for a rulebook of files.
func builtSourceOf(t *testing.T, env, files map[string]string) builtSource {
	t.Helper()
	dir := testenv.TempDir(t)
	s := builtSource{book: filepath.Join(dir, "book"), bare: filepath.ToSlash(filepath.Join(dir, "book.git")), env: env, added: map[string]string{}}
	put(t, s.book, files)
	gitIn(t, s.book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, s.book, "gc.auto", "0")
	gittest.SetConfig(t, s.book, "maintenance.auto", "false")
	commitAll(t, s.book, env)
	gitIn(t, s.book, env, "clone", "-q", "--bare", s.book, s.bare)
	gittest.SetConfig(t, s.bare, "gc.auto", "0")
	gittest.SetConfig(t, s.bare, "maintenance.auto", "false")
	return s
}

// declaring is the line of rulebook.json that declares the rulebook's own
// version, with no comma: a release writes the file with its keys in order,
// and version is then the last.
func declaring(version string) string {
	return "\n  \"version\": \"" + version + "\""
}

// ownerPackage is a package file of the owner's own, outside the book.
func ownerPackage(t *testing.T) string {
	t.Helper()
	dir := testenv.TempDir(t)
	put(t, dir, map[string]string{"rulebook.pkg": "the owner's package\n"})
	return filepath.Join(dir, "rulebook.pkg")
}

// release builds the book as it stands with gragas release, from the release
// before it when there is one, tags the folder with gragas release tag, and
// publishes the tag to the bare repository.
func (s builtSource) release(t *testing.T, previous string) builtRelease {
	t.Helper()
	out := testenv.TempDir(t)
	args := []string{"release", "--releases", out, "--package", ownerPackage(t)}
	// release refuses a checker no row names, so a book with no checkers is given none
	if _, err := os.Stat(filepath.Join(s.book, "checkers.jsonl")); err == nil {
		args = append(args, "--checkers", builtCheckers(t))
	}
	if previous != "" {
		args = append(args, "--previous", previous)
	}
	ends(t, "release --apply", run(t, s.book, s.env, append(args, "--apply")...), 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	put(t, folder, s.added)
	files := folderFiles(t, folder)
	var book struct{ Name, Version string }
	if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil || book.Name == "" {
		t.Fatalf("the release's rulebook.json names no release: %v", err)
	}
	ends(t, "release tag --apply", run(t, s.book, s.env, "release", "tag", folder, "--apply"), 0, "done")
	ref := "refs/tags/v" + book.Version
	gitIn(t, s.bare, s.env, "fetch", "-q", s.book, ref+":"+ref)
	return builtRelease{name: book.Name, version: book.Version, fingerprint: fingerprintOf(t, files), folder: folder, files: files}
}

// moveOn edits the book for its next release: base.targets.1 tightened from
// should to must, base.targets.2 retired, base.errors.1 retired and replaced
// by base.errors.3, which takes its bindings, and the golangci-lint entry of
// go.errors.3 made a warning, which the preset the stand-in writes states.
// The proof grid follows the bindings.
// identity is the version rulebook.json then declares: the one the release
// computes, or "" to leave it as the last release wrote it.
func (s builtSource) moveOn(t *testing.T, identity string) {
	t.Helper()
	const (
		targets = "core/base/rules/targets.jsonl"
		errs    = "core/base/rules/errors.jsonl"
		goErrs  = "language/go/rules/errors.jsonl"
		grid    = "proof/grid.json"
	)
	body := replaced(t, read(t, s.book, targets), `of its own.","strength":"should"`, `of its own.","strength":"must"`, 1)
	kept, _, found := strings.Cut(body, `{"id":"base.targets.2",`)
	if !found {
		t.Fatalf("%s no longer holds base.targets.2", targets)
	}
	write(t, s.book, targets, kept+`{"id":"base.targets.2","statement":"Describe a resource in code and an interface in a spec.",`+
		`"strength":"should","status":"retired","origin":"authored","tags":["base","base.targets","core","owner.alex"]}`+"\n")

	// base.errors.1 stays, retired, and base.errors.3 is its line under the new
	// id, after base.errors.2.
	const id, was = `{"id":"base.errors.1",`, "Return an error with the step that failed in it."
	lines := strings.SplitAfter(read(t, s.book, errs), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], id) {
		t.Fatalf("%s no longer holds base.errors.1 and base.errors.2 alone", errs)
	}
	moved := replaced(t, replaced(t, lines[0], id, `{"id":"base.errors.3",`, 1), was, "Return an error that names the step that failed.", 1)
	retired := id + `"statement":"` + was + `","strength":"must","status":"retired","replaced_by":"base.errors.3",` +
		`"origin":"authored","tags":["base","base.errors","core","owner.alex"]}` + "\n"
	write(t, s.book, errs, retired+lines[1]+moved)

	body = replaced(t, read(t, s.book, goErrs), `"depends":["base.errors.1"]`, `"depends":["base.errors.3"]`, 1)
	write(t, s.book, goErrs, replaced(t, body, `"value":3.5,"severity":"error"`, `"value":3.5,"severity":"warning"`, 1))

	var proof map[string]any
	if err := json.Unmarshal([]byte(read(t, s.book, grid)), &proof); err != nil {
		t.Fatalf("read the proof grid: %v", err)
	}
	cells, ok := proof["cells"].([]any)
	if !ok {
		t.Fatal("the proof grid holds no list of cells")
	}
	proof["cells"] = slices.DeleteFunc(cells, func(c any) bool {
		cell, _ := c.(map[string]any)
		binding, _ := cell["binding"].(string)
		if rest, moved := strings.CutPrefix(binding, "base.errors.1/"); moved {
			cell["binding"] = "base.errors.3/" + rest
		}
		return strings.HasPrefix(binding, "base.targets.2/")
	})
	b, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, s.book, grid, string(b)+"\n")
	if identity != "" {
		write(t, s.book, "rulebook.json", replaced(t, read(t, s.book, "rulebook.json"), declaring("1.2.0"), declaring(identity), 1))
	}
	commitAll(t, s.book, s.env)
}

// TestASecondReleaseIsTaggedFromTheBookTheFirstLeft: the release after the
// first takes its computed version, the run that writes its folder raises the
// rulebook's own version to it, and release tag tags both releases with
// nothing edited by hand. Risk: a rulebook that can publish its first release
// and never a second.
func TestASecondReleaseIsTaggedFromTheBookTheFirstLeft(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	first := source.release(t, "")
	source.moveOn(t, "")
	next := source.release(t, first.folder)
	if next.version == first.version {
		t.Errorf("the second release is %s, as the first", next.version)
	}
	if book := read(t, source.book, "rulebook.json"); !strings.Contains(book, declaring(next.version)) {
		t.Errorf("rulebook.json does not declare release %s:\n%s", next.version, book)
	}
}

// TestAReleaseRefusesAVersionThatIsNeitherTheLastNorTheNext: a rulebook that
// already declares the version the release computes is released, and one that
// declares a version that is neither the last release's nor the computed one
// is refused by that version, with no folder written and the rulebook as it
// was. Risk: a version somebody typed is overwritten unseen, or is published.
func TestAReleaseRefusesAVersionThatIsNeitherTheLastNorTheNext(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	first := source.release(t, "")
	source.moveOn(t, "2.0.0")
	declared := read(t, source.book, "rulebook.json")

	typed := replaced(t, declared, declaring("2.0.0"), declaring("1.7.0"), 1)
	write(t, source.book, "rulebook.json", typed)
	out := testenv.TempDir(t)
	ends(t, "release of a typed version", run(t, source.book, env, "release", "--releases", out, "--checkers", builtCheckers(t), "--package", ownerPackage(t),
		"--previous", first.folder, "--apply"), 5, "refused", "rulebook.json", "1.7.0", first.version, "2.0.0")
	if written, err := os.ReadDir(out); err != nil || len(written) != 0 {
		t.Errorf("a refused release left %d entries in its folder (%v)", len(written), err)
	}
	if now := read(t, source.book, "rulebook.json"); now != typed {
		t.Errorf("a refused release changed rulebook.json:\n%s", now)
	}

	write(t, source.book, "rulebook.json", declared)
	if next := source.release(t, first.folder); next.version != "2.0.0" {
		t.Errorf("the release is %s; want the 2.0.0 the rulebook declares", next.version)
	}
}
