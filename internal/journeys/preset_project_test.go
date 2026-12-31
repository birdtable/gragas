package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// TestPresetStartsNoListInAProject: a project has no upstream list, so preset
// --start-upstream is refused there, as the golden shows. Risk: the flag read
// past and the presets written as if it were not given.
func TestPresetStartsNoListInAProject(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init --apply", run(t, dir, env, append(source.initArgs(built), "--apply")...), 0, "done")
	args := []string{"preset", "--start-upstream", "golangci-lint"}
	r := run(t, dir, env, args...)
	ends(t, "preset --start-upstream in a project", r, 5, "refused")
	uitest.Golden(t, "preset-start-upstream-project-80", scrub(transcript(args, r), dir))
}

// initArgs sets a new project up on release r, with the yes to alex, who
// publishes the one check releasable ships.
func (s builtSource) initArgs(r builtRelease) []string {
	return []string{"init", "--kind", "project", "--rulebook", r.name, "--from", s.bare, "--version", r.version, "--tags", "part:base", "--publisher", "alex"}
}

// initGoArgs sets the project up to follow Go too, whose rules a build places.
func (s builtSource) initGoArgs(r builtRelease) []string {
	return append(s.initArgs(r), "--tags", "part:go")
}

// noGoRuleForBaseAlone: a project that follows base alone is placed no Go rule,
// and init says so, and why: at the targets the stand-in plugin serves, base has
// no rule for the tool.
func noGoRuleForBaseAlone(t *testing.T, env map[string]string, s builtSource, r builtRelease) {
	t.Helper()
	dir := newFolder(t)
	ends(t, "init with base alone, no yes", run(t, dir, env, s.initArgs(r)...), 6,
		"holds none of the release's rules for it, since the project's parts (base) have none")
	ends(t, "init with base alone", run(t, dir, env, append(s.initArgs(r), "--apply")...), 0, "done",
		"holds none of the release's rules for it, since the project's parts (base) have none")
	if got := read(t, dir, placedPreset); strings.Contains(got, "SA4006") {
		t.Errorf("init with base alone placed a Go rule:\n%s", got)
	}
	// preset says the line over a file it leaves as it is, and writes nothing
	for _, args := range [][]string{{"preset"}, {"preset", "--apply"}} {
		ends(t, strings.Join(args, " ")+" over the file as placed", run(t, dir, env, args...), 0, "nothing to do",
			"holds none of the release's rules for it, since the project's parts (base) have none")
	}
	// preset says the line as init does, over a file that is gone
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(placedPreset))); err != nil {
		t.Fatal(err)
	}
	ends(t, "preset with base alone", run(t, dir, env, "preset"), 6,
		"holds none of the release's rules for it, since the project's parts (base) have none")
}

// TestUpgradeSaysAPlacedFileHoldsNoRuleOfItsTool: an upgrade that writes the
// file says so as init does. The source is this test's own, since it moves it
// on. Risk: a project moved to a release whose file holds no rule, with no word
// of it.
func TestUpgradeSaysAPlacedFileHoldsNoRuleOfItsTool(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init with base alone", run(t, dir, env, append(source.initArgs(first), "--apply")...), 0, "done")
	source.moveOn(t, "2.0.0")
	source.release(t, first.folder)
	// over a file the next release leaves as it is, too
	ends(t, "upgrade over the file as placed", run(t, dir, env, "upgrade"), 6,
		"holds none of the release's rules for it, since the project's parts (base) have none")
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(placedPreset))); err != nil {
		t.Fatal(err)
	}
	ends(t, "upgrade with base alone", run(t, dir, env, "upgrade"), 6,
		"holds none of the release's rules for it, since the project's parts (base) have none")
}

// TestUpgradeAndPresetNameALeftOutRuleOverARightFile: a project that follows
// Go has rules the stand-in plugin serves no target of, and preset and upgrade
// each name them over a placed file they leave as it is. The source is this
// test's own, since it moves it on. Risk: a rule that holds nothing, said only
// on the day the file is written.
func TestUpgradeAndPresetNameALeftOutRuleOverARightFile(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ownCommit(t, dir, env)
	ends(t, "init --apply", run(t, dir, env, append(source.initGoArgs(first), "--apply")...), 0, "done")
	left := []string{"the file placed for golangci-lint leaves out ", "go.errors.1", "for a target the tool's plugin doesn't cover"}
	ends(t, "preset over the file as placed", run(t, dir, env, "preset"), 0, append(left, "nothing to do")...)
	// a release that tightens a rule no entry of the file holds
	const targets = "core/base/rules/targets.jsonl"
	write(t, source.book, targets, replaced(t, read(t, source.book, targets), `of its own.","strength":"should"`, `of its own.","strength":"must"`, 1))
	commitAll(t, source.book, env)
	source.release(t, first.folder)
	before := read(t, dir, placedPreset)
	ends(t, "upgrade over the file as placed", run(t, dir, env, "upgrade"), 6, left...)
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	if got := read(t, dir, placedPreset); got != before {
		t.Errorf("the upgrade wrote the placed file, so the line was not said over a file left as it is:\n%s", got)
	}
	addedAsCheckSays(t, "after the upgrade", dir, env)
}

// ownCommit gives the repository in dir a commit of its own.
func ownCommit(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	write(t, dir, "README.md", "a project\n")
	commitAll(t, dir, env)
}

// onlyTheUnservedRules: the one finding of the document that ends the check
// names the release's two must rules no plugin serves, and no row says a kind
// is unnamed.
func onlyTheUnservedRules(t *testing.T, stdout string) {
	t.Helper()
	type finding struct {
		Kind  string `json:"kind"`
		Msg   string `json:"msg"`
		Fails bool   `json:"fails"`
	}
	var doc struct {
		Findings []finding `json:"findings"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("check --json writes no document: %v\n%s", err, stdout)
	}
	var ending []finding
	for _, f := range doc.Findings {
		if f.Fails {
			ending = append(ending, f)
		}
	}
	if len(ending) != 1 || ending[0].Kind != "not-judged" {
		t.Fatalf("the findings that end the check are %+v, want the one of the rules not judged", ending)
	}
	for _, want := range []string{
		"2 must rules are not judged",
		"base.errors.1: is bound only where no plugin of its tool serves it: golangci-lint at config",
		"go.layout.2: is bound only where no plugin of its tool serves it: golangci-lint at config, golangci-lint at dependency",
	} {
		if !strings.Contains(ending[0].Msg, want) {
			t.Errorf("the finding lacks %q: %q", want, ending[0].Msg)
		}
	}
	if strings.Contains(stdout, "names no kind") {
		t.Errorf("check after the git add says a kind is unnamed:\n%s", stdout)
	}
}

// addedAsCheckSays: check names the git add of the folder of the placed file
// git does not track, and once that line is run as printed it says so no more.
// No plugin here reads the tool, so check stays not ready for that alone.
func addedAsCheckSays(t *testing.T, when, dir string, env map[string]string) {
	t.Helper()
	ends(t, "check before the git add "+when, run(t, dir, env, "check"), 4, "its placed file is not tracked", "git add -- .gragas/presets, then gragas check")
	gitIn(t, dir, env, "add", "--", ".gragas/presets")
	after := run(t, dir, env, "check")
	ends(t, "check after the git add "+when, after, 4, "golangci-lint: no reader is held for this tool")
	if said := flat(after.stdout + after.stderr); strings.Contains(said, "not tracked") || strings.Contains(said, "git add") {
		t.Errorf("check after the git add %s still asks for it:\n%s", when, said)
	}
}

// TestInitPlacesAPresetThatPresetKeepsInAProject: the built binary over a
// project set up on a release gragas built, whose tool can't extend an
// installed build. init shows the file and writes nothing before the yes, and
// with it places the release's bytes and holds them in the lock. preset
// --check is done, a file that is gone is written again, one a person changed
// is a finding of --check and refused by --apply, and one behind a link is
// refused with what it leads to left as it was. Other line ends are no change,
// a file the release dropped is named and taken away, and each apply that wrote
// is a line of the history.
// Risk: a project whose linter runs without the rulebook's settings, or a
// person's lines overwritten.
func TestInitPlacesAPresetThatPresetKeepsInAProject(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	want := built.files[releasedPreset]
	if want == "" {
		t.Fatalf("release %s ships no %s", built.version, releasedPreset)
	}
	noGoRuleForBaseAlone(t, env, source, built)
	dir := newFolder(t)
	// a Go rule of the release is scoped to a kind, so the project names it
	args := append(source.initGoArgs(built), "--tags", "kind:service")
	ends(t, "init with no yes", run(t, dir, env, args...), 6, placedPreset, "nothing was changed")
	if _, err := os.Lstat(filepath.Join(dir, ".gragas")); err == nil {
		t.Fatal("a plan wrote the project's folder")
	}
	ownCommit(t, dir, env)
	ends(t, "init --apply", run(t, dir, env, append(args, "--apply")...), 0, "done", "git add -- .gragas/presets")
	addedAsCheckSays(t, "after init", dir, env)
	// No plugin here reads the tool the release binds, so check judges none of
	// its rules and is not ready. Two of its must rules are bound only at
	// targets the tool's plugin doesn't serve, which is the one finding that
	// ends it; no kind is left unnamed. A first check that ends 0 is not shown
	// here.
	ends(t, "check after the git add", run(t, dir, env, "check"), 4, "golangci-lint: no reader is held for this tool")
	onlyTheUnservedRules(t, run(t, dir, env, "check", "--json").stdout)
	if got := read(t, dir, placedPreset); got != want {
		t.Fatalf("init placed\n%s\nwant the release's\n%s", got, want)
	}
	held := projectLockOf(t, dir).Tools
	if len(held) != 1 || held[0].Path != placedPreset || held[0].Digest != sha256Of([]byte(want)) {
		t.Errorf("the lock holds the tool files %+v, want %s at its digest", held, placedPreset)
	}
	ends(t, "preset --check", run(t, dir, env, "preset", "--check"), 0, "none differs")

	file := filepath.Join(dir, filepath.FromSlash(placedPreset))
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	ends(t, "preset with no yes", run(t, dir, env, "preset"), 6, placedPreset, "gone")
	if _, err := os.Lstat(file); err == nil {
		t.Fatal("a dry run wrote the file")
	}
	ends(t, "preset --apply", run(t, dir, env, "preset", "--apply"), 0, "written")
	if got := read(t, dir, placedPreset); got != want {
		t.Errorf("preset wrote\n%s\nwant the release's\n%s", got, want)
	}
	ends(t, "a second apply", run(t, dir, env, "preset", "--apply"), 0, "nothing to do")
	// as a file preset placed where git tracked none
	gitIn(t, dir, env, "rm", "--cached", "-q", "--", placedPreset)
	addedAsCheckSays(t, "after preset", dir, env)

	write(t, dir, placedPreset, strings.ReplaceAll(want, "\n", "\r\n"))
	ends(t, "preset --check of other line ends", run(t, dir, env, "preset", "--check"), 0, "none differs")
	ends(t, "preset --apply over other line ends", run(t, dir, env, "preset", "--apply"), 0, "nothing to do")

	const dropped = ".gragas/presets/another/old.conf"
	if err := os.MkdirAll(filepath.Join(dir, ".gragas", "presets", "another"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, dropped, "old\n")
	lock := read(t, dir, ".gragas/lock.json")
	write(t, dir, ".gragas/lock.json", strings.Replace(lock, `"tools":[`, `"tools":[{"digest":"`+sha256Of([]byte("old\n"))+`","path":"`+dropped+`"},`, 1))
	ends(t, "preset --check of a file the release dropped", run(t, dir, env, "preset", "--check"), 1, dropped, "places it no more, so gragas preset --apply takes it away")
	ends(t, "preset --apply of a file the release dropped", run(t, dir, env, "preset", "--apply"), 0, "1 removed")
	if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(dropped))); err == nil {
		t.Error("the file the release dropped is still there")
	}
	if got := read(t, dir, ".gragas/lock.json"); got != lock {
		t.Errorf("the lock is\n%s\nwant it as before the file was held\n%s", got, lock)
	}
	const yes = `"entity":"release:fixture-base@1.2.0 publisher:alex check:wrapcheck-plugin","format":3,"kind":"publisher"`
	if got := read(t, dir, ".gragas/history.jsonl"); strings.Count(got, "\n") != 4 || strings.Count(got, yes) != 1 || strings.Count(got, `"kind":"preset"`) != 2 {
		t.Errorf("the history holds\n%s\nwant init's line, the publisher's yes and one for each preset that wrote", got)
	}

	write(t, dir, placedPreset, want+"a line of the team's own\n")
	before := filesBelow(t, dir)
	ends(t, "preset --check of a changed file", run(t, dir, env, "preset", "--check"), 1, placedPreset, "differs")
	ends(t, "preset --apply over a changed file", run(t, dir, env, "preset", "--apply"), 5, "refused", placedPreset, "was changed")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Error("a refused apply changed the project's files")
	}

	outside := filepath.Join(testenv.TempDir(t), "outside.conf")
	filestest.WriteFile(t, outside, []byte("outside\n"))
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, outside, file)
	ends(t, "preset --apply over a link", run(t, dir, env, "preset", "--apply"), 5, "refused", placedPreset, "is a link")
	if to, err := os.Readlink(file); err != nil || to != outside {
		t.Errorf("the link leads to %q, %v after the apply; want it as it was", to, err)
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "outside\n" {
		t.Errorf("what the link leads to is %q, %v; want it unchanged", got, err)
	}
}

// TestPresetInAProjectWhoseReleasePlacesNothingEndsNotReady: a release none of
// whose tools needs a file in the project ends 4 with and without --check, and
// nothing is written. Risk: a check that compared nothing and ended green.
func TestPresetInAProjectWhoseReleasePlacesNothingEndsNotReady(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	built := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init --apply", run(t, dir, env, append(source.initArgs(built), "--apply")...), 0, "done")
	before := filesBelow(t, dir)
	for _, flag := range []string{"--check", "--apply"} {
		ends(t, "preset "+flag, run(t, dir, env, "preset", flag), 4, "not ready", "places no file in a project")
	}
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Error("a preset with nothing to place changed the project's files")
	}
}
