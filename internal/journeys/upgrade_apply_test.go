package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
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
}

// newBuiltSource is the base fixture in a repository of its own, and a bare
// clone of it that holds no tag yet. With placing, the book also locks the
// stand-in as golangci-lint's plugin, whose preset is placed in a project.
func newBuiltSource(t *testing.T, env map[string]string, placing bool) builtSource {
	t.Helper()
	dir := t.TempDir()
	s := builtSource{book: filepath.Join(dir, "book"), bare: filepath.ToSlash(filepath.Join(dir, "book.git")), env: env}
	put(t, s.book, releasable(t))
	gitIn(t, s.book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, s.book, "gc.auto", "0")
	gittest.SetConfig(t, s.book, "maintenance.auto", "false")
	if placing {
		servePresetsWired(t, s.book, func(args ...string) result { return run(t, s.book, env, args...) }, placedWiring)
	}
	commitAll(t, s.book, env)
	gitIn(t, s.book, env, "clone", "-q", "--bare", s.book, s.bare)
	gittest.SetConfig(t, s.bare, "gc.auto", "0")
	gittest.SetConfig(t, s.bare, "maintenance.auto", "false")
	return s
}

// release builds the book as it stands with gragas release, from the release
// before it when there is one, tags the folder with gragas release tag, and
// publishes the tag to the bare repository.
func (s builtSource) release(t *testing.T, previous string) builtRelease {
	t.Helper()
	out := t.TempDir()
	args := []string{"release", "--releases", out, "--package", filepath.Join(s.book, "rulebook.yaml")}
	if previous != "" {
		args = append(args, "--previous", previous)
	}
	ends(t, "release --apply", run(t, s.book, s.env, append(args, "--apply")...), 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	files := folderFiles(t, folder)
	var bundle struct {
		Identity struct{ Name, Version string }
	}
	if err := json.Unmarshal([]byte(files["bundle.json"]), &bundle); err != nil || bundle.Identity.Name == "" {
		t.Fatalf("the release's bundle.json names no release: %v", err)
	}
	ends(t, "release tag --apply", run(t, s.book, s.env, "release", "tag", folder, "--apply"), 0, "done")
	ref := "refs/tags/v" + bundle.Identity.Version
	gitIn(t, s.bare, s.env, "fetch", "-q", s.book, ref+":"+ref)
	return builtRelease{name: bundle.Identity.Name, version: bundle.Identity.Version, fingerprint: fingerprintOf(t, files), folder: folder, files: files}
}

// moveOn edits the book for its next release: base.targets.1 tightened from
// should to must, base.targets.2 retired, base.errors.1 renumbered to
// base.errors.3 with its old id kept as an alias, and the golangci-lint entry
// of go.errors.3 made a warning, which the preset the stand-in writes states.
// The proof grid follows the bindings.
// identity is the version rulebook.yaml then declares: the one the release
// computes, or "" to leave it as the last release wrote it.
func (s builtSource) moveOn(t *testing.T, identity string) {
	t.Helper()
	const (
		targets = "core/base/rules/targets.yaml"
		errs    = "core/base/rules/errors.yaml"
		goErrs  = "language/go/rules/errors.yaml"
		grid    = "proof/grid.json"
	)
	body := read(t, s.book, targets)
	body = replaced(t, body, "of its own.\n    strength: should\n", "of its own.\n    strength: must\n", 1)
	kept, _, found := strings.Cut(body, "  - id: base.targets.2\n")
	if !found {
		t.Fatalf("%s no longer holds base.targets.2", targets)
	}
	write(t, s.book, targets, kept+"  - id: base.targets.2\n    statement: Describe a resource in code and an interface in a spec.\n"+
		"    strength: should\n    status: retired\n    origin: authored\n")
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), "  - id: base.errors.1\n", "  - id: base.errors.3\n    aliases: [base.errors.1]\n", 1))
	body = replaced(t, read(t, s.book, goErrs), "depends: [base.errors.1]", "depends: [base.errors.3]", 1)
	write(t, s.book, goErrs, replaced(t, body, "value: 3.5\n        severity: error\n", "value: 3.5\n        severity: warning\n", 1))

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
		if rest, renumbered := strings.CutPrefix(binding, "base.errors.1/"); renumbered {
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
		write(t, s.book, "rulebook.yaml", replaced(t, read(t, s.book, "rulebook.yaml"), "\nversion: 1.2.0\n", "\nversion: "+identity+"\n", 1))
	}
	commitAll(t, s.book, s.env)
}

// initOn sets a new project up on release r, with one waiver of
// base.errors.1, and commits it.
func (s builtSource) initOn(t *testing.T, r builtRelease) string {
	t.Helper()
	dir := newFolder(t)
	ends(t, "init on release "+r.version, run(t, dir, s.env, "init", "--kind", "project", "--rulebook", r.name, "--from", s.bare,
		"--version", r.version, "--parts", "base", "--apply"), 0, "done")
	write(t, dir, filepath.Join(".gragas", "waivers.yaml"), "format: 1\nwaivers:\n  - id: w-1\n    rule: base.errors.1\n    path: internal/legacy\n"+
		"    reason: Old code.\n    kind: legacy\n    owner: o\n    expiry: \"2099-12-31\"\n    created: {who: o, when: \"2026-01-01\"}\n    state: active\n")
	commitAll(t, dir, s.env)
	return dir
}

// projectLock is what these journeys read of a project's lock.
type projectLock struct {
	Version, Fingerprint string
	Files, Tools         []struct{ Path, Digest string }
}

func projectLockOf(t *testing.T, dir string) projectLock {
	t.Helper()
	var l projectLock
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "lock.json"))), &l); err != nil {
		t.Fatalf("read the lock: %v", err)
	}
	return l
}

// onRelease fails the journey unless the pin and the lock of the project in
// dir both name release r at its fingerprint.
func onRelease(t *testing.T, dir string, r builtRelease) {
	t.Helper()
	pin := read(t, dir, filepath.Join(".gragas", "pin.json"))
	if !strings.Contains(pin, `"version":"`+r.version+`"`) || !strings.Contains(pin, r.fingerprint) {
		t.Errorf("the pin is\n%s\nwant release %s at %s", pin, r.version, r.fingerprint)
	}
	l := projectLockOf(t, dir)
	if l.Version != r.version || l.Fingerprint != r.fingerprint || len(l.Files) != len(r.files) {
		t.Errorf("the lock holds release %s at %s with %d files; want %s at %s with %d", l.Version, l.Fingerprint, len(l.Files), r.version, r.fingerprint, len(r.files))
	}
}

// placedPreset is where a project keeps the golangci-lint preset gragas
// placed, and releasedPreset where a release ships it.
const (
	placedPreset   = ".gragas/presets/golangci-lint/" + presetFile
	releasedPreset = "presets/golangci-lint/" + presetFile
)

// TestASecondReleaseIsTaggedFromTheBookTheFirstLeft: the release after the
// first takes its computed version, the run that writes its folder raises the
// rulebook's own version to it, and release tag tags both releases with
// nothing edited by hand. Risk: a rulebook that can publish its first release
// and never a second.
func TestASecondReleaseIsTaggedFromTheBookTheFirstLeft(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env, false)
	first := source.release(t, "")
	source.moveOn(t, "")
	next := source.release(t, first.folder)
	if next.version == first.version {
		t.Errorf("the second release is %s, as the first", next.version)
	}
	if book := read(t, source.book, "rulebook.yaml"); !strings.Contains(book, "\nversion: "+next.version+"\n") {
		t.Errorf("rulebook.yaml does not declare release %s:\n%s", next.version, book)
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
	source := newBuiltSource(t, env, false)
	first := source.release(t, "")
	source.moveOn(t, "2.0.0")
	declared := read(t, source.book, "rulebook.yaml")

	typed := replaced(t, declared, "\nversion: 2.0.0\n", "\nversion: 1.7.0\n", 1)
	write(t, source.book, "rulebook.yaml", typed)
	out := t.TempDir()
	ends(t, "release of a typed version", run(t, source.book, env, "release", "--releases", out, "--package", filepath.Join(source.book, "rulebook.yaml"),
		"--previous", first.folder, "--apply"), 5, "refused", "rulebook.yaml", "1.7.0", first.version, "2.0.0")
	if written, err := os.ReadDir(out); err != nil || len(written) != 0 {
		t.Errorf("a refused release left %d entries in its folder (%v)", len(written), err)
	}
	if now := read(t, source.book, "rulebook.yaml"); now != typed {
		t.Errorf("a refused release changed rulebook.yaml:\n%s", now)
	}

	write(t, source.book, "rulebook.yaml", declared)
	if next := source.release(t, first.folder); next.version != "2.0.0" {
		t.Errorf("the release is %s; want the 2.0.0 the rulebook declares", next.version)
	}
}

// TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply: a project set up
// by init on a release that gragas release built and release tag tagged is
// moved to the next one. The plan names the rule tightened, the one retired
// and the waiver re-keyed, and writes nothing. With --apply the pin, the lock
// and the waiver are at the next release and the history gains one line;
// check then finds no upgrade owed and no installed file that differs, and a
// second upgrade ends done and changes nothing. Risk: an upgrade that moves
// the pin without the lock, loses a waiver, or never reaches its goal.
func TestAProjectOnABuiltReleaseIsMovedToTheNextByUpgradeApply(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env, false)
	first := source.release(t, "")
	dir := source.initOn(t, first)
	onRelease(t, dir, first)
	source.moveOn(t, "2.0.0")
	next := source.release(t, first.folder)

	before := filesBelow(t, dir)
	ends(t, "upgrade", run(t, dir, env, "upgrade"), 6, "from release "+first.version+" to "+next.version,
		"rule base.targets.1: should to must", "rule base.targets.2: active to retired",
		"base.errors.1 is base.errors.3 in "+next.version, next.fingerprint, "nothing was changed", "gragas upgrade --apply")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("the plan of an upgrade changed the project's files")
	}

	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	onRelease(t, dir, next)
	waivers := read(t, dir, filepath.Join(".gragas", "waivers.yaml"))
	if !strings.Contains(waivers, "rule: base.errors.3\n") || strings.Contains(waivers, "rule: base.errors.1\n") {
		t.Errorf("the waiver was not re-keyed to base.errors.3:\n%s", waivers)
	}
	history := filepath.Join(".gragas", "history.jsonl")
	was, now := before[filepath.ToSlash(history)], read(t, dir, history)
	if was == "" || !strings.HasPrefix(now, was) || strings.Count(now, "\n") != strings.Count(was, "\n")+1 {
		t.Errorf("the history is\n%s\nwant one line added to\n%s", now, was)
	}
	ends(t, "check after the upgrade", run(t, dir, env, "check", "--fail-on", "upgrade-owed,installed-file-differs"), 0, "done")

	applied := filesBelow(t, dir)
	ends(t, "a second upgrade", run(t, dir, env, "upgrade", "--apply"), 0, "done", "nothing to upgrade")
	if now := filesBelow(t, dir); !maps.Equal(now, applied) {
		t.Error("a second upgrade changed the project's files")
	}
}

// TestAnUpgradePlacesThePresetAgainAndLeavesOneAPersonChanged: the preset init
// placed is the first release's, and upgrade --apply places the next one's,
// with its digest in the lock. A placed preset a person changed is refused by
// name, and no file of the project is written. Risk: a project judged by the
// new rules with the old settings, or a person's edit overwritten.
func TestAnUpgradePlacesThePresetAgainAndLeavesOneAPersonChanged(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env, true)
	first := source.release(t, "")
	untouched, edited := source.initOn(t, first), source.initOn(t, first)
	source.moveOn(t, "2.0.0")
	next := source.release(t, first.folder)
	if first.files[releasedPreset] == next.files[releasedPreset] {
		t.Fatalf("the two releases ship the same %s", releasedPreset)
	}

	placed := filesBelow(t, untouched)[placedPreset]
	if placed != first.files[releasedPreset] {
		t.Fatalf("init on release %s placed %q at %s; want the release's preset", first.version, placed, placedPreset)
	}
	ends(t, "upgrade --apply", run(t, untouched, env, "upgrade", "--apply"), 0, "done")
	if got := read(t, untouched, placedPreset); got != next.files[releasedPreset] {
		t.Errorf("%s is\n%s\nwant the preset of release %s", placedPreset, got, next.version)
	}
	if !slices.ContainsFunc(projectLockOf(t, untouched).Tools, func(f struct{ Path, Digest string }) bool { return f.Path == placedPreset }) {
		t.Errorf("the lock names no %s", placedPreset)
	}

	write(t, edited, placedPreset, placed+"# a line of the team's own\n")
	before := filesBelow(t, edited)
	ends(t, "upgrade over a changed preset", run(t, edited, env, "upgrade", "--apply"), 5, "refused", placedPreset)
	if now := filesBelow(t, edited); !maps.Equal(now, before) {
		t.Error("an upgrade that was refused changed the project's files")
	}
}

// TestAnUpgradeTakesOverAFileThatIsAlreadyThePresetItPlaces: the next release
// ships a preset the project's own release did not, and a file is already at
// the path it is placed at. One that is byte for byte that preset is taken
// over: the plan says so and the lock holds it. Any other is refused by name,
// and no file of the project is written. Risk: a file nobody placed is
// overwritten, or one that is right stops the upgrade.
func TestAnUpgradeTakesOverAFileThatIsAlreadyThePresetItPlaces(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env, false)
	first := source.release(t, "")
	if _, ships := first.files[releasedPreset]; ships {
		t.Fatalf("release %s ships %s already", first.version, releasedPreset)
	}
	same, other := source.initOn(t, first), source.initOn(t, first)
	servePresetsWired(t, source.book, func(args ...string) result { return run(t, source.book, env, args...) }, placedWiring)
	source.moveOn(t, "2.0.0")
	next := source.release(t, first.folder)
	preset := next.files[releasedPreset]
	if preset == "" {
		t.Fatalf("release %s ships no %s", next.version, releasedPreset)
	}

	put(t, same, map[string]string{placedPreset: preset})
	ends(t, "upgrade over the same file", run(t, same, env, "upgrade", "--apply"), 0, "done", placedPreset, "already there")
	if got := read(t, same, placedPreset); got != preset {
		t.Errorf("%s is\n%s\nwant it as it was", placedPreset, got)
	}
	if !slices.ContainsFunc(projectLockOf(t, same).Tools, func(f struct{ Path, Digest string }) bool { return f.Path == placedPreset }) {
		t.Errorf("the lock names no %s", placedPreset)
	}

	put(t, other, map[string]string{placedPreset: "# a file of the team's own\n"})
	before := filesBelow(t, other)
	ends(t, "upgrade over another file", run(t, other, env, "upgrade", "--apply"), 5, "refused", placedPreset)
	if now := filesBelow(t, other); !maps.Equal(now, before) {
		t.Error("an upgrade that was refused changed the project's files")
	}
}

// TestAProjectPinnedByHandToASourceTagIsSetUpOnABuiltReleaseByInit: a project
// whose pin was written by hand names a tag that holds the rulebook's source
// and no bundle, with the content hash of that tree, and has no lock. upgrade
// says in one line that the pinned release holds no bundle and that gragas
// init sets the project up. init on a built release shows the pin it
// replaces, writes nothing without --apply, and with it leaves the pin and
// the lock at the built release. Risk: the projects there are today are told
// to run a command that then refuses their pin.
func TestAProjectPinnedByHandToASourceTagIsSetUpOnABuiltReleaseByInit(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env, false)
	gitIn(t, source.book, env, "tag", "-a", "-m", "the source at 1.1.0", "v1.1.0")
	gitIn(t, source.bare, env, "fetch", "-q", source.book, "refs/tags/v1.1.0:refs/tags/v1.1.0")
	tree := fingerprintOf(t, releasable(t))
	built := source.release(t, "")

	dir := newFolder(t)
	put(t, dir, map[string]string{".gragas/pin.json": pinLine(tree, `"format":1,"rulebook":"`+built.name+`","source":`+strconv.Quote(source.bare)+
		`,"tags":["part:base"],"version":"1.1.0"`)})
	commitAll(t, dir, env)

	before := filesBelow(t, dir)
	ends(t, "upgrade from a source tag", run(t, dir, env, "upgrade"), 4, "not ready", "1.1.0", "holds no bundle", "gragas init")
	setUp := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source.bare, "--version", built.version, "--parts", "base"}
	ends(t, "init over a pin of a source tag", run(t, dir, env, setUp...), 6, "1.1.0", built.version, "nothing was changed")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a plan changed the project's files")
	}
	ends(t, "init --apply over a pin of a source tag", run(t, dir, env, append(setUp, "--apply")...), 0, "done")
	onRelease(t, dir, built)
}
