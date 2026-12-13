package journeys

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/treesum"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// fixtureParentPin is where fixture-base's rulebook.yaml says its parent,
// fixture-parent 0.9.0, is fetched from and the content hash it is held to:
// a host no journey reaches. A journey that fetches the parent points the
// pin at a release on this machine (localParent).
const fixtureParentPin = "  source: https://example.com/fixture-parent.git\n  content_hash: t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640\n"

// overlayRepo is fixture-base, an overlay of fixture-parent 0.9.0 that
// excludes std.errors.2 and has lifted its exclusion of std.errors.3.
func overlayRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal/host/assets/fixture/base"), dir)
	return dir
}

// parentBundle is the parent stand-in, the bundle of fixture-parent 0.9.0.
func parentBundle(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleRoot(), "internal/core/api/testdata/parent/bundle.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fingerprintOf is the t2: tree sum of files, as the release holding them at
// its root has: the content hash its publisher gives.
func fingerprintOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, filepath.FromSlash(name))), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filepath.FromSlash(name), body)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	skip := func(rel string) bool { return rel == ".git" || strings.HasPrefix(rel, ".git/") }
	sum, _, err := treesum.Sum(root, ".", treesum.Caps{Entries: 20_000, Bytes: 256 << 20, Skip: skip})
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// parentRepo is a bare repository on this machine whose tag v0.9.0 holds a
// release of fixture-parent as its publisher keeps one: bundle as
// bundle.json at the root of the tree, the tag annotated with the release's
// name, version and fingerprint. It answers the bare repository's path as a
// pin's source spells it, and the fingerprint, the content hash the publisher
// gives. The journeys reach gragas only as its binary, so the fingerprint is
// the tree sum of the files, worked out here by the package that links it.
func parentRepo(t *testing.T, env map[string]string, bundle string) (source, hash string) {
	t.Helper()
	hash = fingerprintOf(t, map[string]string{"bundle.json": bundle})
	work := t.TempDir()
	write(t, work, "bundle.json", bundle)
	gitIn(t, work, env, "init", "-q")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	// the bytes committed are the bytes hashed, whatever core.autocrlf the
	// machine's git has
	gitIn(t, work, env, "-c", "core.autocrlf=false", "add", "-A")
	gitIn(t, work, env, "-c", "core.autocrlf=false", "commit", "-q", "-m", "release")
	gitIn(t, work, env, "tag", "-a", "-m", "release fixture-parent 0.9.0\n\nfingerprint: "+hash, "v0.9.0")
	bare := filepath.Join(t.TempDir(), "parent.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	return filepath.ToSlash(bare), hash
}

// pinParent points the extends of the overlay in dir at source, held to
// hash.
func pinParent(t *testing.T, dir, source, hash string) {
	t.Helper()
	id := read(t, dir, "rulebook.yaml")
	if !strings.Contains(id, fixtureParentPin) {
		t.Fatalf("rulebook.yaml does not pin the parent as fixture-base does:\n%s", id)
	}
	write(t, dir, "rulebook.yaml", strings.Replace(id, fixtureParentPin, "  source: "+source+"\n  content_hash: "+hash+"\n", 1))
}

// localParent points the overlay in dir at a release of the parent stand-in
// on this machine, held to its content hash, and answers its source. The
// releases cache holds nothing of it yet. A journey that fetches keeps env's
// folders short (shortFolders).
func localParent(t *testing.T, dir string, env map[string]string) string {
	t.Helper()
	source, hash := parentRepo(t, env, parentBundle(t))
	pinParent(t, dir, source, hash)
	return source
}

// fetchParent fetches the parent localParent pinned as a person does, by a
// change run with --apply: here one its plan refuses once it has read the
// parent, std.errors.9 being no rule of it, so the release is in the cache
// and nothing in dir is written.
func fetchParent(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	r := run(t, dir, env, with([]string{"rule", "exclude", "std.errors.9"}, append(decided("No such rule"), "--apply")...)...)
	ends(t, "the fetch of the parent", r, 5, "refused")
	if !cachedParent(t, env) {
		t.Fatalf("a run with --apply did not keep the parent it read\n%s%s", r.stdout, r.stderr)
	}
}

// squeezed is s with no white space at all, so a check reads a message
// whatever the width wrapped it at, a path longer than a line cut in two
// among it.
func squeezed(s string) string { return strings.Join(strings.Fields(s), "") }

// says fails the journey unless r said want, wherever its lines broke.
func says(t *testing.T, what string, r result, want string) {
	t.Helper()
	if !strings.Contains(squeezed(r.stdout+r.stderr), squeezed(want)) {
		t.Fatalf("%s: lacks %q\n%s%s", what, want, r.stdout, r.stderr)
	}
}

// cachedParent says whether the releases cache holds a release's bundle:
// a folder a fetch kept.
func cachedParent(t *testing.T, env map[string]string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(filepath.Join(appFolders(t, env).Cache, "releases"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "bundle.json" {
			found = true
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return found
}

// lastEnding is the closing word the run log holds for the last run.
func lastEnding(t *testing.T, env map[string]string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(appFolders(t, env).State, "runs.jsonl"))
	if err != nil {
		t.Fatalf("no run record: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	// go-run's runlog calls the closing word outcome.
	var r struct {
		Ending string `json:"outcome"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &r); err != nil {
		t.Fatal(err)
	}
	return r.Ending
}

func decided(title string) []string {
	return []string{"--decision-title", title, "--decision-text", "The house reads the parent's rule this way."}
}

// nothingFetchedYet is the start of the exclude journey over an empty
// releases cache: check and validate read the cache alone, and a dry run of
// exclude fetches nothing and is not ready, naming the fetch from source as
// its plan's first step and the same command with --apply. None of them
// fetches the parent or writes the overlay in dir.
func nothingFetchedYet(t *testing.T, dir string, env map[string]string, source string, exclude []string) {
	t.Helper()
	exclusions, was := read(t, dir, "exclusions.yaml"), hist(t, dir)
	run(t, dir, env, "check")
	v := run(t, dir, env, "validate")
	if !strings.Contains(flat(v.stdout), "parent not fetched: fixture-parent 0.9.0, so") || cachedParent(t, env) {
		t.Fatalf("check and validate over an empty cache: validate exit %d, the cache holds the parent: %t\n%s%s", v.code, cachedParent(t, env), v.stdout, v.stderr)
	}

	r := run(t, dir, env, exclude...)
	ends(t, "a dry run over an empty cache", r, 4, "not ready", "gragas rule exclude std.errors.4", "--apply")
	says(t, "a dry run over an empty cache", r,
		"the parent fixture-parent 0.9.0 is not in the releases cache, and a run without --apply fetches nothing: the first step of the plan is to fetch release 0.9.0 of fixture-parent from "+source)
	if cachedParent(t, env) || read(t, dir, "exclusions.yaml") != exclusions || hist(t, dir) != was {
		t.Fatalf("a dry run fetched or wrote:\n%s", r.stdout)
	}
}

// TestExcludeAndIncludeOverTheParentStandIn is the done-when of exclude and
// include on the binary, over fixture-base pinned to a release of the parent
// stand-in in a bare repository on this machine, with an empty releases
// cache. check and validate read the cache alone and fetch nothing; a dry run
// fetches nothing either, and is not ready naming the fetch as its plan's
// first step and the same command with --apply. With --apply, exclude
// fetches the parent, then writes the record and one history line, its plan
// naming the fetch. With the source gone, the next runs read the parent from
// the cache and fetch nothing: again is nothing to do, include lifts it and
// keeps the record, include of a rule not excluded is usage and of one the
// parent retired is not ready. Each ending is in the run log. Risk: an
// overlay that drops a parent's rule with no record, a lift that deletes
// one, or a run that fetches where it should read the cache alone.
func TestExcludeAndIncludeOverTheParentStandIn(t *testing.T) {
	t.Parallel()
	dir, env := overlayRepo(t), ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	source := localParent(t, dir, env)
	exclusions, was := read(t, dir, "exclusions.yaml"), hist(t, dir)
	step := func(code int, word string, args ...string) result {
		t.Helper()
		r := run(t, dir, env, append(args, "--apply")...)
		if r.code != code || !strings.Contains(r.stdout, word) {
			t.Fatalf("%v: exit %d, want %d and %q\n%s%s", args, r.code, code, word, r.stdout, r.stderr)
		}
		if got := lastEnding(t, env); got != word {
			t.Fatalf("%v: the run log ends %q, want %q", args, got, word)
		}
		return r
	}
	exclude4 := with([]string{"rule", "exclude", "std.errors.4"}, decided("Not for this house")...)

	nothingFetchedYet(t, dir, env, source, exclude4)

	r := step(0, "done", exclude4...)
	says(t, "exclude --apply", r, "fetched release 0.9.0 of fixture-parent from "+source+" into the releases cache")
	if !cachedParent(t, env) {
		t.Fatalf("exclude --apply kept nothing:\n%s", r.stdout)
	}
	ex := read(t, dir, "exclusions.yaml")
	if !strings.HasPrefix(ex, exclusions) || !strings.Contains(ex[len(exclusions):], "  - overlay: fixture-base\n    rule: std.errors.4\n    number: 1\n    decision: decide-exclude-std-errors-4\n") {
		t.Errorf("exclusions.yaml:\n%s", ex)
	}
	h := read(t, dir, "history.jsonl")
	if hist(t, dir) != was+1 || !strings.Contains(h, `"entity":"exclusion:fixture-base/std.errors.4/1"`) || !strings.Contains(h, `"kind":"exclude"`) {
		t.Errorf("history:\n%s", h)
	}

	// the source gone, every later run reads the parent from the cache
	if err := os.Rename(filepath.FromSlash(source), filepath.FromSlash(source)+".gone"); err != nil {
		t.Fatal(err)
	}
	if v := run(t, dir, env, "validate"); v.code != 0 || strings.Contains(flat(v.stdout), "parent not fetched") {
		t.Errorf("validate after exclude: exit %d\n%s%s", v.code, v.stdout, v.stderr)
	}

	again := step(0, "done", "rule", "exclude", "std.errors.4", "--decision", "decide-exclude-std-errors-4")
	if !strings.Contains(again.stdout, "nothing to do") || read(t, dir, "exclusions.yaml") != ex || hist(t, dir) != was+1 {
		t.Errorf("exclude twice:\n%s", again.stdout)
	}

	exclude3 := with([]string{"rule", "exclude", "std.errors.3"}, decided("Not again")...)
	if d := run(t, dir, env, exclude3...); !strings.Contains(flat(d.stdout), "read from the releases cache") || !strings.Contains(flat(d.stdout), "nothing was fetched") {
		t.Errorf("the plan of a second exclude does not say it read the cache alone: exit %d\n%s%s", d.code, d.stdout, d.stderr)
	}
	r = step(0, "done", exclude3...)
	if !strings.Contains(read(t, dir, "exclusions.yaml"), "rule: std.errors.3\n    number: 2\n") {
		t.Error("an exclusion after a lifted one does not take the next number")
	}
	if strings.Contains(squeezed(r.stdout), squeezed("fetched release")) {
		t.Errorf("a second exclude says it fetched:\n%s", r.stdout)
	}

	ex = read(t, dir, "exclusions.yaml")
	step(0, "done", with([]string{"rule", "include", "std.errors.4"}, decided("Back in this house")...)...)
	lifted := read(t, dir, "exclusions.yaml")
	if len(lifted) <= len(ex) || !strings.Contains(lifted, "    lifted:\n      decision: decide-include-std-errors-4\n") || !strings.Contains(lifted, "rule: std.errors.4\n    number: 1\n    decision: decide-exclude-std-errors-4\n") {
		t.Errorf("include did not keep the record:\n%s", lifted)
	}
	h = read(t, dir, "history.jsonl")
	if hist(t, dir) != was+3 || !strings.Contains(h, `"kind":"include"`) {
		t.Errorf("history:\n%s", h)
	}
	if v := run(t, dir, env, "validate"); v.code != 0 {
		t.Errorf("validate after include: exit %d\n%s%s", v.code, v.stdout, v.stderr)
	}

	step(2, "usage", with([]string{"rule", "include", "std.errors.4"}, "--decision", "decide-include-std-errors-4")...)
	step(0, "done", with([]string{"rule", "exclude", "std.errors.5"}, decided("Gone upstream")...)...)
	r = step(4, "not ready", with([]string{"rule", "include", "std.errors.5"}, decided("Want it back")...)...)
	if !strings.Contains(flat(r.stdout), "retired in fixture-parent 0.9.0") {
		t.Errorf("include of a retired rule:\n%s", r.stdout)
	}
	step(5, "refused", with([]string{"rule", "exclude", "std.errors.9"}, decided("No such rule")...)...)
	if hist(t, dir) != was+4 {
		t.Errorf("history holds %d lines after the refusals, want %d", hist(t, dir), was+4)
	}
}

// TestExcludeInABaseIsRefused: a base has no parent to drop a rule of.
func TestExcludeInABaseIsRefused(t *testing.T) {
	t.Parallel()
	dir, env := historyRepo(t, ""), ruleEnv(t)
	r := run(t, dir, env, with([]string{"rule", "exclude", "std.errors.1"}, append(decided("Not here"), "--apply")...)...)
	if r.code != 5 || !strings.Contains(r.stdout, "refused") || !strings.Contains(flat(r.stdout), "only an overlay can exclude") {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := lastEnding(t, env); got != "refused" {
		t.Errorf("the run log ends %q", got)
	}
}

// TestAParentNotAtThePinsHashIsRefusedAndOneNotReachedIsNotReady: exclude
// --apply over an empty releases cache, on the binary. A parent whose release
// has another content hash than the pin's is refused, exit 5, naming the
// mismatch and the field, and nothing of it is cached; a parent at a source
// no network reaches is not ready, exit 4, naming the pin, and nothing is
// cached. Neither writes the overlay. Risk: a release read whose hash is not
// the maintainer's, or a fetch that fails silent.
func TestAParentNotAtThePinsHashIsRefusedAndOneNotReachedIsNotReady(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		pin  func(t *testing.T, dir string, env map[string]string)
		code int
		says []string
	}{
		{"a wrong hash", func(t *testing.T, dir string, env map[string]string) {
			t.Helper()
			source, _ := parentRepo(t, env, parentBundle(t))
			pinParent(t, dir, source, "t2:"+strings.Repeat("0", 64))
		}, 5, []string{"refused", "parent not fetched: fixture-parent 0.9.0", "hash-mismatch", "extends.content_hash"}},
		{"no network", func(t *testing.T, dir string, env map[string]string) {
			t.Helper()
			_, hash := parentRepo(t, env, parentBundle(t))
			pinParent(t, dir, "https://127.0.0.1:1/fixture-parent.git", hash)
		}, 4, []string{"not ready", "parent not fetched: fixture-parent 0.9.0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, env := overlayRepo(t), ruleEnv(t)
			shortFolders(t, env)
			tc.pin(t, dir, env)
			exclusions, was := read(t, dir, "exclusions.yaml"), hist(t, dir)
			r := run(t, dir, env, with([]string{"rule", "exclude", "std.errors.4"}, append(decided("Not for this house"), "--apply")...)...)
			ends(t, tc.name, r, tc.code, tc.says...)
			if cachedParent(t, env) {
				t.Errorf("%s: the parent was cached", tc.name)
			}
			if read(t, dir, "exclusions.yaml") != exclusions || hist(t, dir) != was {
				t.Errorf("%s: the overlay was written", tc.name)
			}
		})
	}
}

// TestTwoBranchesThatTookOneNumberAreListedByValidate: the merge of two
// branches that each excluded a rule holds its key twice; validate lists the
// second record with the line of the first.
func TestTwoBranchesThatTookOneNumberAreListedByValidate(t *testing.T) {
	t.Parallel()
	dir, env := overlayRepo(t), ruleEnv(t)
	second := "  - overlay: fixture-base\n    rule: std.errors.2\n    number: 1\n    decision: house-call\n    who: alex\n    when: \"2026-10-23T09:00:00Z\"\n"
	filestest.WriteFile(t, filepath.Join(dir, "exclusions.yaml"), []byte(read(t, dir, "exclusions.yaml")+second))
	r := run(t, dir, env, "validate")
	if r.code != 1 || !strings.Contains(r.stdout, "exclusions.yaml:19  the exclusion fixture-base/std.errors.2/1 is written twice\n") || !strings.Contains(r.stdout, "(first on line 3)") {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// flat is s with every run of spaces and line breaks one space, so a check
// reads a message whatever the width wrapped it at.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }
