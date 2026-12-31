package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// The harness plugin of these journeys. Its version is one no release has, so
// a release's version stands in the lock once.
const (
	moveHarness        = "helper"
	moveHarnessVersion = "9.9.0"
)

// TestAProjectOnAReleaseWithNoRulebookIsMovedByTheStepsItIsTold: a project
// with no files for agents, pinned on a release that holds no rulebook.json,
// takes the lock out, keeps the pin and runs init with a newer release, its
// parts and no kind tag, as it has none. Each gragas line is run first without
// --apply and then as its plan gives it. check ends not ready before, and done
// after. Risk: a project told to delete its lock by steps that then refuse its
// pin.
func TestAProjectOnAReleaseWithNoRulebookIsMovedByTheStepsItIsTold(t *testing.T) {
	t.Parallel()
	env, source, first, dir := onBuiltRelease(t)
	next := movedRelease(t, source, first)
	ontoNoTable(t, source, first, dir)

	takeOutTheLock(t, dir)
	asPlanned(t, dir, env, "init of the newer release", "init", "--version", next.version, "--tags", "part:base")

	onRelease(t, dir, next)
	checked(t, dir, env, "after the move")
}

// TestAProjectWithAHarnessIsMovedOffAReleaseWithNoRulebookByTheStepsItIsTold:
// the same move with a harness plugin's files for agents in the project, which
// takes all four steps: opt the harness out, take the lock out, init on the
// newer release and opt it back in. Both releases ship the harness, and the
// approval is of the bytes, so no plugin is added or approved again.
// Risk: a project left with files for agents no lock lists, which init then
// will not write over.
func TestAProjectWithAHarnessIsMovedOffAReleaseWithNoRulebookByTheStepsItIsTold(t *testing.T) {
	t.Parallel()
	env, source, first, dir := onBuiltRelease(t, takesFromNone, harnessAdded)
	asPlanned(t, dir, env, "init --agents", "init", "--agents", moveHarness)
	index := filepath.Join(dir, ".helper", "RULES.md")
	if _, err := os.Stat(index); err != nil {
		t.Fatalf("init --agents wrote no index: %v", err)
	}
	checked(t, dir, env, "with the files for agents")
	commitAll(t, dir, env)
	next := movedRelease(t, source, first)
	ontoNoTable(t, source, first, dir)

	asPlanned(t, dir, env, "init --no-agents", "init", "--no-agents", moveHarness)
	if _, err := os.Stat(index); !os.IsNotExist(err) {
		t.Errorf("init --no-agents left the index: %v", err)
	}
	takeOutTheLock(t, dir)
	asPlanned(t, dir, env, "init of the newer release", "init", "--version", next.version, "--tags", "part:base")
	asPlanned(t, dir, env, "init --agents again", "init", "--agents", moveHarness)

	onRelease(t, dir, next)
	if _, err := os.Stat(index); err != nil {
		t.Errorf("init --agents wrote no index again: %v", err)
	}
	checked(t, dir, env, "after the move")
}

// TestAProjectWithAPlacedPresetIsMovedOffAReleaseWithNoRulebookByTheStepsItIsTold:
// the same move with a preset the release placed in the project, which the
// newer release changes. With the lock gone nothing says gragas placed the
// file, so init refuses and names it; it is moved out of the project and the
// step runs again. No plugin reads golangci-lint here, so check ends not ready
// for it before the move and after. Risk: a project told two steps of which
// the second is refused, with no word of what to do.
func TestAProjectWithAPlacedPresetIsMovedOffAReleaseWithNoRulebookByTheStepsItIsTold(t *testing.T) {
	t.Parallel()
	const noReader = "golangci-lint: no reader is held for this tool"
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init on the first release", run(t, dir, env, append(source.initGoArgs(first), "--apply")...), 0, "done")
	ends(t, "check after init", run(t, dir, env, "check"), 4, noReader)
	commitAll(t, dir, env)
	next := movedRelease(t, source, first)
	if next.files[releasedPreset] == first.files[releasedPreset] {
		t.Fatalf("release %s ships the preset of %s; want another", next.version, first.version)
	}
	ontoNoTable(t, source, first, dir)

	takeOutTheLock(t, dir)
	args := []string{"init", "--version", next.version, "--tags", "part:base,part:go"}
	write(t, dir, placedPreset, first.files[releasedPreset]+"# mine\n")
	before := filesBelow(t, dir)
	ends(t, "init over the placed preset", run(t, dir, env, append(slices.Clone(args), "--apply")...), 5, placedPreset, "gragas did not place it", "# mine")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Error("a refused init changed the project's files")
	}
	if err := os.Rename(filepath.Join(dir, filepath.FromSlash(placedPreset)), filepath.Join(t.TempDir(), presetFile)); err != nil {
		t.Fatal(err)
	}
	asPlanned(t, dir, env, "init of the newer release", args...)

	onRelease(t, dir, next)
	if got := read(t, dir, placedPreset); got != next.files[releasedPreset] {
		t.Errorf("init placed\n%s\nwant the newer release's\n%s", got, next.files[releasedPreset])
	}
	ends(t, "check after the move", run(t, dir, env, "check"), 4, noReader)
	noGoRuleForBaseAlone(t, env, source, next)
}

// onBuiltRelease is a project on the first release of a source of its own,
// which check ends done on.
func onBuiltRelease(t *testing.T, edits ...func(*testing.T, builtSource)) (map[string]string, builtSource, builtRelease, string) {
	t.Helper()
	env, source, first, dir := initOnBuiltRelease(t, edits...)
	checked(t, dir, env, "after init")
	commitAll(t, dir, env)
	return env, source, first, dir
}

// initOnBuiltRelease is onBuiltRelease before its first check, for a test whose
// settings name something by the project's folder.
func initOnBuiltRelease(t *testing.T, edits ...func(*testing.T, builtSource)) (map[string]string, builtSource, builtRelease, string) {
	t.Helper()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	taskBound(t, source)
	judgedAlone(t, source)
	for _, edit := range edits {
		edit(t, source)
	}
	// an edit may commit what it wrote, and then nothing is left to commit here
	if gitIn(t, source.book, env, "status", "--porcelain") != "" {
		commitAll(t, source.book, env)
	}
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init on the first release", run(t, dir, env, append(source.initArgs(first), "--apply")...), 0, "done")
	write(t, dir, "Taskfile.yml", gateTaskfile)
	return env, source, first, dir
}

// takesFromNone takes the imports out of the source's rulebook, which extends none:
// gragas writes no files for agents for a rulebook that takes rules from
// another, whose own tables hold a part of its rules.
func takesFromNone(t *testing.T, s builtSource) {
	t.Helper()
	body := read(t, s.book, "rulebook.json")
	from, to := strings.Index(body, `  "imports": [`), strings.Index(body, `  "tested_tools": [`)
	if from < 0 || to < from {
		t.Fatalf("rulebook.json holds no imports before its tested_tools:\n%s", body)
	}
	write(t, s.book, "rulebook.json", body[:from]+body[to:])
}

// movedRelease releases the source again, after its rules moved on.
func movedRelease(t *testing.T, source builtSource, first builtRelease) builtRelease {
	t.Helper()
	source.moveOn(t, "2.0.0")
	return source.release(t, first.folder)
}

// ontoNoTable leaves the project in dir as one on an older release: release
// 0.0.1 is first without its rulebook.json, under a tag that states its
// fingerprint as release tag does, and the pin and the lock name it. No gragas
// here sets a project up on such a release, so the two records are rewritten.
func ontoNoTable(t *testing.T, source builtSource, first builtRelease, dir string) {
	t.Helper()
	const version = "0.0.1"
	files := map[string]string{}
	for name, body := range first.files {
		if name != "rulebook.json" {
			files[name] = body
		}
	}
	sum := fingerprintOf(t, files)

	message := gitIn(t, source.bare, source.env, "tag", "-l", "--format=%(contents)", "v"+first.version)
	message = replaced(t, message, first.version, version, 1)
	message = replaced(t, message, first.fingerprint, sum, 1)
	note := t.TempDir()
	put(t, note, map[string]string{"message": message})

	old := t.TempDir()
	put(t, old, files)
	gitIn(t, old, source.env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, old, "gc.auto", "0")
	gittest.SetConfig(t, old, "maintenance.auto", "false")
	commitAll(t, old, source.env)
	gitIn(t, old, source.env, "tag", "-a", "-F", filepath.Join(note, "message"), "v"+version)
	ref := "refs/tags/v" + version
	gitIn(t, source.bare, source.env, "fetch", "-q", old, ref+":"+ref)

	// init lays the pin out and not the lock, so the key is found at any spacing
	was := regexp.MustCompile(`("version":\s*")` + regexp.QuoteMeta(first.version) + `"`)
	for _, name := range []string{"pin.json", "lock.json"} {
		at := filepath.Join(".gragas", name)
		text := read(t, dir, at)
		if n := len(was.FindAllString(text, -1)); n != 1 {
			t.Fatalf("%s names version %s %d times, want 1:\n%s", name, first.version, n, text)
		}
		write(t, dir, at, was.ReplaceAllString(text, "${1}"+version+`"`))
	}
	lockAt := filepath.Join(".gragas", "lock.json")
	write(t, dir, lockAt, replaced(t, read(t, dir, lockAt), `"fingerprint":"`+first.fingerprint+`"`, `"fingerprint":"`+sum+`"`, 1))
	// a lock of such a release lists no rulebook.json
	lock := filepath.Join(".gragas", "lock.json")
	listed := regexp.MustCompile(`\{[^{}]*"rulebook\.json"[^{}]*\},`)
	held := read(t, dir, lock)
	if n := len(listed.FindAllString(held, -1)); n != 1 {
		t.Fatalf("the lock lists rulebook.json %d times, want 1:\n%s", n, held)
	}
	write(t, dir, lock, listed.ReplaceAllString(held, ""))
	// check fetches nothing, so the release is brought to the cache first, as
	// a project on it has it there.
	ends(t, "fetch of the release with no rulebook.json", run(t, dir, source.env, "fetch", "--apply"), 0, "is fetched")
	ends(t, "check on the release with no rulebook.json", run(t, dir, source.env, "check"), 4, "holds no rulebook.json")
	commitAll(t, dir, source.env)
}

// harnessAdded adds the harness plugin to the source's rulebook and approves it,
// so each release of the source ships it. It has no hook, so it asks for no line
// in a settings file. A harness runs no program: its module is empty.
func harnessAdded(t *testing.T, s builtSource) {
	t.Helper()
	folder := filepath.Join("author", moveHarness, moveHarnessVersion)
	manifest := `{"contract":4,"harness":{"folder":".helper","index":"RULES.md"},"kind":"harness","name":"` + moveHarness +
		`","needs":[],"version":"` + moveHarnessVersion + `","wasm":"` + sha256Of([]byte(pluginWasm)) + `"}` + "\n"
	put(t, filepath.Join(s.book, folder), map[string]string{"plugin.json": manifest, "plugin.wasm": pluginWasm})
	ends(t, "plugin add", run(t, s.book, s.env, "plugin", "add", filepath.ToSlash(folder), "--apply"), 0, "done")
	ref := moveHarness + "@" + moveHarnessVersion
	shown := run(t, s.book, s.env, "plugin", "approve", ref)
	digest := recordDigest.FindString(shown.stdout + shown.stderr)
	if digest == "" {
		t.Fatalf("plugin approve shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	ends(t, "plugin approve", run(t, s.book, s.env, "plugin", "approve", ref, "--digest", digest, "--apply"), 0, "done")
}

// takeOutTheLock is the step that deletes the lock and leaves the pin.
func takeOutTheLock(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, ".gragas", "lock.json")); err != nil {
		t.Fatal(err)
	}
}

// asPlanned runs a gragas line of the steps as they say to: without --apply,
// to read its plan, and then as the plan gives it.
func asPlanned(t *testing.T, dir string, env map[string]string, what string, args ...string) {
	t.Helper()
	ends(t, what+", its plan", run(t, dir, env, args...), 6, "nothing was changed")
	_, apply := nextLine(t, run(t, dir, env, append(slices.Clone(args), "--json")...))
	ends(t, what+", as the plan gives it", run(t, dir, env, apply...), 0, "done")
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
