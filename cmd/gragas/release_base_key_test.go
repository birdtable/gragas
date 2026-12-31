package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestASecondBaseKeyTakesNoBaseAway: a rulebook.json that states its base and
// then a second key that reads as no base is refused by every command, by that
// key or by the lock of the base it states.
//
// Risk: one reader takes the second key for the base and reads none, so what
// the base locks is not held, while the load still takes the first.
func TestASecondBaseKeyTakesNoBaseAway(t *testing.T) {
	t.Parallel()
	base := regexp.MustCompile(`("base": \{[^}]*\},)`)
	for _, key := range []string{"Base", "base"} {
		for _, what := range []string{"a relation to no rule", "a skip of a locked rule"} {
			t.Run(key+", "+what, func(t *testing.T) {
				t.Parallel()
				relation := ""
				if what == "a relation to no rule" {
					relation = "relates"
				}
				r := newRelatedOver(t, `"lock":["base.general.1"],`, relation, "base.general.9", "error")
				book := base.ReplaceAllString(readIn(t, r.dir, "rulebook.json"), `${1} "`+key+`": null,`)
				if what == "a skip of a locked rule" {
					book = strings.Replace(book, "{", `{"skip":[{"rule":"base.general.1","reason":"r"}],`, 1)
				}
				if !strings.Contains(book, `"`+key+`": null`) {
					t.Fatalf("the second key is not written:\n%s", book)
				}
				writeIn(t, r.dir, "rulebook.json", book)
				r.commit()
				for _, args := range [][]string{{"check"}, {"validate"}, {"release", "--releases", testenv.TempDir(t), "--apply"}} {
					code, said := r.run(args...)
					held := what == "a skip of a locked rule" && strings.Contains(said, "base.general.1 is locked by the rulebook company")
					if code == 0 || !held && !strings.Contains(said, `"`+key+`"`) {
						t.Errorf("gragas %v: exit %d, want the key %q refused or the lock held\n%s", args, code, key, said)
					}
				}
			})
		}
	}
}

// TestAKeyInBaseInAnotherCaseTakesNoLockAway: a rulebook.json whose base names
// a release that locks a rule, and then holds Version and Fingerprint of an
// older release that locks nothing, is refused by every command, and so is a
// base that holds a key of no meaning.
//
// Risk: one reader takes a key in another case for the one the load takes, so
// the rulebook is held to the locks of a release it does not say it is on.
func TestAKeyInBaseInAnotherCaseTakesNoLockAway(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	edit(t, baseDir, "rules.jsonl", `"proposed"`, `"active"`)
	versions := testenv.TempDir(t)
	released := map[string]bool{}
	release := func() string {
		t.Helper()
		if code, said := baseRun("release", "--releases", versions, "--apply"); code != 0 {
			t.Fatalf("the base's release: exit %d\n%s", code, said)
		}
		folders, err := os.ReadDir(versions)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range folders {
			if !released[f.Name()] {
				released[f.Name()] = true
				return f.Name()
			}
		}
		t.Fatalf("the base's release wrote no new version: %v", folders)
		return ""
	}
	older := release()
	edit(t, baseDir, "rulebook.json", `"version": "1.0.0"`, `"version": "1.1.0"`)
	edit(t, baseDir, "rulebook.json", "{", `{"lock":["base.general.1"],`)
	newer := release()

	_, dir, run, commit := tablesProject(t)
	edit(t, dir, "rules.jsonl", "base.general.1", "base.general.2")
	was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
	write := func(base, lines string) {
		t.Helper()
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  \"base\": {"+base+"},"+lines, 1))
	}
	named := func(version, print string) string {
		return `"name": "company", "version": "` + version + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + print + `"`
	}
	printOf := func(version string) string {
		t.Helper()
		write(named(version, ""), "")
		_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
		print := regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said)
		if print == "" {
			t.Fatalf("the release over %s names no fingerprint:\n%s", version, said)
		}
		return print
	}
	olderPrint, newerPrint := printOf(older), printOf(newer)
	refused := func(what string, want ...string) {
		t.Helper()
		commit()
		for _, args := range [][]string{{"check"}, {"validate"}, {"release", "--releases", testenv.TempDir(t), "--apply"}} {
			code, said := run(args...)
			if code == 0 || !slices.ContainsFunc(want, func(w string) bool { return strings.Contains(said, w) }) {
				t.Errorf("gragas %v with %s: exit %d, want one of %q\n%s", args, what, code, want, said)
			}
		}
	}
	const skip = `"skip":[{"rule":"base.general.1","reason":"r"}],`
	write(named(newer, newerPrint)+`, "Version": "`+older+`", "Fingerprint": "`+olderPrint+`"`, skip)
	refused("the older release under Version and Fingerprint", "Version", "base.general.1 is locked by the rulebook company")
	write(named(newer, newerPrint)+`, "takes": []`, "")
	refused("a key of no meaning in base", "takes")
}
