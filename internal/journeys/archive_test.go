package journeys

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// The rule map an archive of example in favour of fixture-parent stands on, and
// the rows of the maps that are refused: one that leads to a rule the successor
// has retired, and one of a rule example does not hold active.
const (
	successorMap = "rulemap/fixture-parent.json"
	secondRule   = `{"id":"go.errors.2","statement":"Name the call that failed.","strength":"should","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}]}` + "\n"
	rowOne       = `{"left":"go.errors.1","arrived":"std.errors.1","mark":"same","reason":"the same demand"}`
	rowTwo       = `{"left":"go.errors.2","mark":"none","reason":"fixture-parent has no such rule"}`
	rowRetired   = `{"left":"go.errors.2","arrived":"std.errors.5","mark":"same","reason":"the same demand"}`
)

// towardSuccessor is a rule map of example toward release 0.9.0 of
// fixture-parent from source, its content hash being hash, with rows.
func towardSuccessor(source, hash string, rows ...string) string {
	return fmt.Sprintf(`{"format":3,"toward":"fixture-parent","version":"0.9.0","source":%q,"fingerprint":%q,"rows":[%s]}`+"\n",
		source, hash, strings.Join(rows, ","))
}

// archivableBook is the rulebook example with two active rules and the whole
// rule map toward release 0.9.0 of fixture-parent from source, its content hash
// being hash.
func archivableBook(source, hash string) map[string]string {
	book := projectBook()
	return plus(book, map[string]string{
		rulesFile:    book[rulesFile] + secondRule,
		successorMap: towardSuccessor(source, hash, rowOne, rowTwo),
	})
}

// dayShown is a day as a screen prints it.
var dayShown = regexp.MustCompile(`\b2[0-9]{3}-[0-9]{2}-[0-9]{2}\b`)

// archiveShown is what a run in dir showed, with no path, day or run id in it.
func archiveShown(line []string, r result, dir string) string {
	return dayShown.ReplaceAllString(runMasked(scrub(transcript(line, r), dir)), "<day>")
}

// archiving is the rulebook example, committed with its release tagged v1.0.0,
// which then declared fixture-parent and a rule map toward it. The first
// archive fetched that release of fixture-parent into the releases cache.
func archiving(t *testing.T, env map[string]string) (dir, source, hash string) {
	t.Helper()
	dir = testenv.TempDir(t)
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	put(t, dir, projectBook())
	commitAll(t, dir, env)
	gitIn(t, dir, env, "tag", "v1.0.0")
	source, hash = parentRepo(t, env, parentFiles(t))
	put(t, dir, archivableBook(source, hash))
	ends(t, "archive --apply with nothing fetched", run(t, dir, env, "archive", "fixture-parent", "--apply"), 6, "--confirm did not name the rulebook example")
	commitAll(t, dir, env)
	return dir, source, hash
}

// archivableRepo is archivableBook in a folder root, which declares
// fixture-parent at a URL, the same in every root. The crash child answers it
// from the folder releases beside the root, as switchableRepo's.
func archivableRepo(t *testing.T) string {
	t.Helper()
	base := testenv.TempDir(t)
	dir := filepath.Join(base, "root")
	parent := parentFiles(t)
	hash := fingerprintOf(t, parent)
	releases := map[string]string{"releases/0.9.0.tag": "release fixture-parent 0.9.0\n\nfingerprint: " + hash + "\n"}
	for name, body := range parent {
		releases["releases/0.9.0/"+name] = body
	}
	put(t, base, releases)
	put(t, dir, archivableBook("https://rules.example.test/parent.git", hash))
	return dir
}

// seedArchive has the release an archive reads in the cache before the kills:
// an archive that is not confirmed fetches it and writes nothing.
func (r *commandRoot) seedArchive(t *testing.T, w workload) {
	t.Helper()
	if w.Seed != "archivable" {
		return
	}
	if res := r.runTo(t, nil, "archive", "fixture-parent", "--apply"); res.code != 6 {
		t.Fatalf("archive not confirmed: exit %d, want 6\n%s%s", res.code, res.stdout, res.stderr)
	}
}

// TestAnArchiveIsPlannedThenWrittenAndNamesTheSuccessorToAProject: the built
// binary in a rulebook with a whole rule map toward the rulebook that takes its
// place. A dry run plans the archive and says what the owner does next; --apply
// with no --confirm, and with the successor's name, ends declined, naming this
// rulebook; each writes nothing. With the name, withdrawn.json holds the
// archive, and the same line again has nothing to do. A project that pins a
// release of this rulebook then hears of the successor from fetch and from
// check.
//
// Risk: an archive written with no name typed, or one no project ever hears of.
func TestAnArchiveIsPlannedThenWrittenAndNamesTheSuccessorToAProject(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	book, _, _ := archiving(t, env)
	before := filesBelow(t, book)

	line := []string{"archive", "fixture-parent"}
	plan := run(t, book, env, line...)
	ends(t, "archive", plan, 6, "with the successor fixture-parent", "each active rule has a row, 2 in all", "release this rulebook", "push withdrawn.json", "nothing was changed")
	goldenShown(t, "archive-plan-80", archiveShown(line, plan, book))
	unnamed := []string{"archive", "fixture-parent", "--apply"}
	declined := run(t, book, env, unnamed...)
	ends(t, "archive --apply with no --confirm", declined, 6, "--confirm did not name the rulebook example")
	goldenShown(t, "archive-unconfirmed-80", archiveShown(unnamed, declined, book))
	ends(t, "archive --confirm of the successor", run(t, book, env, "archive", "fixture-parent", "--apply", "--confirm", "fixture-parent"), 6,
		"--confirm named fixture-parent, not the rulebook example")
	if now := filesBelow(t, book); !maps.Equal(now, before) {
		t.Fatal("an archive that was not confirmed changed the rulebook's files")
	}

	named := []string{"archive", "fixture-parent", "--apply", "--confirm", "example"}
	done := run(t, book, env, named...)
	ends(t, "archive --apply --confirm", done, 0, "done", "is archived, with the successor fixture-parent")
	goldenShown(t, "archive-applied-80", archiveShown(named, done, book))
	list := read(t, book, "withdrawn.json")
	if !strings.Contains(list, `"successor": "fixture-parent"`) {
		t.Fatalf("withdrawn.json names no successor:\n%s", list)
	}
	ends(t, "the same archive again", run(t, book, env, named...), 0, "nothing to do")
	if again := read(t, book, "withdrawn.json"); again != list {
		t.Errorf("the same archive again left\n%s\nwant\n%s", again, list)
	}
	ends(t, "an archive with another successor", run(t, book, env, "archive", "globex", "--apply", "--confirm", "example"), 5, "never taken back")

	commitAll(t, book, env)
	bare := filepath.Join(testenv.TempDir(t), "book.git")
	gitIn(t, book, env, "clone", "-q", "--bare", book, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	dir := projectRepo(t, "gate")
	releasePin(t, dir, filepath.ToSlash(bare))
	lockExample(t, dir)
	ends(t, "fetch --apply in a project", run(t, dir, env, "fetch", "--apply"), 0,
		"warning: the rulebook example is archived", `with the successor "fixture-parent"`)
	check := run(t, dir, env, "check")
	if said := flat(check.stdout + check.stderr); !strings.Contains(said, "archived") || !strings.Contains(said, "fixture-parent") {
		t.Errorf("check in the project does not name the successor: exit %d\n%s%s", check.code, check.stdout, check.stderr)
	}
}

// TestTheReleaseAnArchiveAsksForHoldsTheRuleMap: a rulebook released as 1.0.0
// writes the rule map toward its successor and is archived, with no other
// change. The line the archive ends on runs, and the release it asks for, over
// the folder of 1.0.0, is a patch that names the map and holds it. A release
// over that one has nothing to release.
//
// Risk: the list sends each project to the successor, and no release says where
// its rules went.
func TestTheReleaseAnArchiveAsksForHoldsTheRuleMap(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	source, hash := parentRepo(t, env, parentFiles(t))
	files := archivableBook(source, hash)
	mapped := map[string]string{successorMap: files[successorMap]}
	delete(files, successorMap)
	// a release names the oldest gragas that reads it: here the built binary's own
	files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"name":"example"`, `"min_engine":"1.2.3","name":"example"`, 1)
	book, out := testenv.TempDir(t), testenv.TempDir(t)
	gitIn(t, book, env, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	put(t, book, files)
	commitAll(t, book, env)
	ends(t, "the first release", run(t, book, env, "release", "--releases", out, "--apply"), 0, "done")
	first := filepath.Join(out, "1.0.0")
	if _, held := folderFiles(t, first)[successorMap]; held {
		t.Fatalf("control: release 1.0.0 holds %s", successorMap)
	}

	put(t, book, mapped)
	ends(t, "archive --apply with nothing fetched", run(t, book, env, "archive", "fixture-parent", "--apply"), 6, "--confirm did not name the rulebook example")
	ends(t, "archive --apply --confirm", run(t, book, env, "archive", "fixture-parent", "--apply", "--confirm", "example"), 0, "gragas release --help")
	commitAll(t, book, env)
	ends(t, "the line the archive ends on", run(t, book, env, "release", "--help"), 0, "--releases", "--previous")
	ends(t, "the release after the archive", run(t, book, env, "release", "--releases", out, "--previous", first, "--apply"), 0,
		"done", "the rule map "+successorMap+" is new")
	second := filepath.Join(out, "1.0.1")
	if got := folderFiles(t, second)[successorMap]; !strings.Contains(got, "std.errors.1") || !strings.Contains(got, "go.errors.2") {
		t.Fatalf("release 1.0.1 holds %s as %q; want a row for each active rule", successorMap, got)
	}
	ends(t, "a release over that one", run(t, book, env, "release", "--releases", out, "--previous", second), 0, "nothing to release")
}

// TestAnArchiveWithoutAWholeRuleMapIsRefusedByName: with no rule map toward the
// successor, with one that lacks a row for an active rule, and with one whose
// row leads to a rule the successor has retired, an archive is refused, by the
// file and by each rule, and writes nothing.
//
// Risk: a project is told to switch and is not told where a rule went.
func TestAnArchiveWithoutAWholeRuleMapIsRefusedByName(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	book, source, hash := archiving(t, env)
	line := []string{"archive", "fixture-parent", "--apply", "--confirm", "example"}
	for _, c := range []struct {
		golden, rows string
		says         []string
	}{
		{"archive-no-map-80", "", []string{successorMap + " is not there"}},
		{"archive-rule-without-a-row-80", towardSuccessor(source, hash, rowOne), []string{successorMap + " has no row for these active rules: go.errors.2"}},
		{"archive-row-to-a-retired-rule-80", towardSuccessor(source, hash, rowOne, rowRetired), []string{successorMap, "std.errors.5", "retired"}},
	} {
		if err := os.RemoveAll(filepath.Join(book, "rulemap")); err != nil {
			t.Fatal(err)
		}
		if c.rows != "" {
			put(t, book, map[string]string{successorMap: c.rows})
		}
		before := filesBelow(t, book)
		r := run(t, book, env, line...)
		ends(t, c.golden, r, 5, append(c.says, "refused")...)
		goldenShown(t, c.golden, archiveShown(line, r, book))
		if now := filesBelow(t, book); !maps.Equal(now, before) {
			t.Fatalf("%s: a refused archive changed the rulebook's files", c.golden)
		}
	}
}
