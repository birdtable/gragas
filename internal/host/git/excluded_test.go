package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// TestExcludedByExactCaseIsTheSameWhateverIgnoreCaseSays: in a repository
// whose own config says core.ignorecase=true, and in one that says false, a
// question by exact case is answered by exact case. Planted failure: the
// match run in that repository, under its config.
func TestExcludedByExactCaseIsTheSameWhateverIgnoreCaseSays(t *testing.T) {
	t.Parallel()
	for _, says := range []string{"true", "false"} {
		home, root := makeHistory(t, contracttest.TheHistory())
		story(t, home, string(root), "config", "core.ignorecase", says)
		g := adapter(t, configtest.Git(t), home)
		for patterns, want := range map[string][]string{
			"*.TXT\n": {}, "readme\n": {}, "README\n": {"README"}, "READM?\n": {"README"},
			"[A-Z]EADME\n": {"README"}, "\\README\n": {"README"},
		} {
			if got, err := g.Excluded(t.Context(), root, "", []byte(patterns), false); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("ignorecase %s: Excluded(%q) by exact case = %q, %v; want %q", says, patterns, got, err, want)
			}
		}
	}
}

// TestExcludedByExactCaseTakesWhatGitTakes: a named class and a range over
// capitals' bounds are answered by exact case, where core.ignorecase is true
// too. Planted failure: the match run under the project's config.
func TestExcludedByExactCaseTakesWhatGitTakes(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	story(t, home, string(root), "config", "core.ignorecase", "true")
	g := adapter(t, configtest.Git(t), home)
	for patterns, want := range map[string][]string{"[[:upper:]]EADME\n": {"README"}, "[[:lower:]]EADME\n": {}, "[A-z]EADME\n": {"README"}} {
		if got, err := g.Excluded(t.Context(), root, "", []byte(patterns), false); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Excluded(%q) by exact case = %q, %v; want %q", patterns, got, err, want)
		}
	}
}

// TestExcludedAnswersEveryFileOfOneSpelling: two files of the index that
// differ by case alone are both answered. Planted failure: the question asked
// by exact case.
func TestExcludedAnswersEveryFileOfOneSpelling(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	dir := string(root)
	blob := story(t, home, dir, "rev-parse", ":README")
	story(t, home, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+",ReadMe")
	g := adapter(t, configtest.Git(t), home)
	got, err := g.Excluded(t.Context(), root, "", []byte("readme\n"), true)
	if want := []string{"README", "ReadMe"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Excluded(readme) = %q, %v; want %q", got, err, want)
	}
}

// TestExcludedRefusesWhatItCannotMatch: with letters of either case alike, a
// mixed range and a file beside a folder of its spelling are errors, each in
// gragas's own words, and the second names no path. Planted failures: one of
// them answered; gitrun's own error, which quotes the path, handed on.
func TestExcludedRefusesWhatItCannotMatch(t *testing.T) {
	t.Parallel()
	const mixed, beside = "a range that cannot be written without case", "a file and a folder whose names differ by case alone"
	for name, c := range map[string]struct {
		adds     []string
		patterns string
		fold     bool
		says     string
	}{
		"a mixed range":            {nil, "[A-z]*\n", true, mixed},
		"a range that ends at a [": {nil, "[A-[:alpha:]*\n", true, mixed},
		"a file beside a folder":   {[]string{"docs", "Docs/x"}, "x\n", true, beside},
	} {
		home, root := makeHistory(t, contracttest.TheHistory())
		dir := string(root)
		story(t, home, dir, "config", "core.ignorecase", "true")
		blob := story(t, home, dir, "rev-parse", ":README")
		for _, p := range c.adds {
			story(t, home, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+p)
		}
		g := adapter(t, configtest.Git(t), home)
		got, err := g.Excluded(t.Context(), root, "", []byte(c.patterns), c.fold)
		if err == nil || !strings.Contains(err.Error(), c.says) || strings.Contains(strings.ToLower(err.Error()), "docs") {
			t.Errorf("%s: Excluded = %q, %v; want an error that says %q and names no path", name, got, err, c.says)
		}
	}
}

// TestExcludedBlamesTheCaseOfNamesOnlyWithFold: a value gitrun refuses is said
// to be a file and a folder whose names differ by case alone where letters of
// either case are alike, and by exact case it is the general failure. Planted
// failure: the reason given whatever was asked.
func TestExcludedBlamesTheCaseOfNamesOnlyWithFold(t *testing.T) {
	t.Parallel()
	home, _ := makeHistory(t, contracttest.TheHistory())
	g := adapter(t, configtest.Git(t), home)
	for fold, want := range map[bool]string{true: "whose names differ by case alone", false: "the files could not be matched against the patterns"} {
		said := git.UnmatchedValue(g, fold).Error()
		if !strings.Contains(said, want) || !fold && strings.Contains(said, "case alone") {
			t.Errorf("fold %t: the error says %q, want %q", fold, said, want)
		}
	}
}

// TestExcludedEachAnswersEachTextByItself: several texts, matched in one
// index, are each answered alone, the first again as at first. One that cannot
// be written without case is Unwritable, told from one that leaves nothing
// out.
// Planted failure: a text that is Unwritable left out of the answer, so each
// after it is answered in another's place.
func TestExcludedEachAnswersEachTextByItself(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	g := adapter(t, configtest.Git(t), home)
	long := []byte("README\nempty\n")
	got, err := g.ExcludedEach(t.Context(), root, "", [][]byte{long, []byte("x\n"), []byte("[A-z]*\n"), []byte("rules/\n"), long}, true)
	both := model.Match{Files: []string{"README", "empty"}}
	want := []model.Match{both, {Files: []string{}}, {Unwritable: true}, {Files: []string{"rules/a.yaml"}}, both}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ExcludedEach = %+v, %v; want %+v", got, err, want)
	}
}

// TestExcludedEachMakesTheIndexOnce: the files are set into the run's index
// and the index listed once for any number of texts, and each text costs one
// match. Planted failure: the index made again for each text.
func TestExcludedEachMakesTheIndexOnce(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	g := adapter(t, configtest.Git(t), home)
	texts := [][]byte{[]byte("README\n"), []byte("empty\n"), []byte("rules/\n")}
	if _, err := g.ExcludedEach(t.Context(), root, "", texts, true); err != nil {
		t.Fatal(err)
	}
	runs := map[string]int{}
	for _, r := range g.Ran() {
		runs[r.Verb]++
	}
	for verb, want := range map[string]int{"match-index": 1, "match-taken": 1, "match": len(texts)} {
		if runs[verb] != want {
			t.Errorf("%d runs of %s, want %d: %s", runs[verb], verb, want, git.Shown(g.Ran()))
		}
	}
}

// TestExcludedRefusesAPathGitDidNotTake: a path that git update-index skips,
// while it exits 0, is an error that names it, with letters of either case
// alike and by exact case, never a shorter answer. git~1 is such a path on
// every system while core.protectNTFS is on, its default; the setup alone
// turns it off, to plant it. Several texts get the same error and no answer.
// Planted failure: gitrun's own error handed on, which has no PathNotTaken.
func TestExcludedRefusesAPathGitDidNotTake(t *testing.T) {
	t.Parallel()
	for _, fold := range []bool{true, false} {
		home, root := makeHistory(t, contracttest.TheHistory())
		dir := string(root)
		blob := story(t, home, dir, "rev-parse", ":README")
		story(t, home, dir, "-c", "core.protectNTFS=false", "update-index", "--add", "--cacheinfo", "100644,"+blob+",git~1")
		g := adapter(t, configtest.Git(t), home)
		got, err := g.Excluded(t.Context(), root, "", []byte("README\n"), fold)
		if _, ok := errors.AsType[interface {
			error
			PathNotTaken() string
		}](err); !ok || !strings.Contains(err.Error(), `the first "git~1"`) {
			t.Errorf("fold %t: Excluded = %q, %v; want git~1 not taken", fold, got, err)
		}
		if each, err := g.ExcludedEach(t.Context(), root, "", [][]byte{[]byte("README\n"), []byte("empty\n")}, fold); err == nil || each != nil {
			t.Errorf("fold %t: ExcludedEach = %+v, %v; want no answer and an error", fold, each, err)
		}
	}
}

// TestExcludedMasksThePathGitDidNotTake: the path git did not take is said as
// Config.Say has it, in the error's words and in PathNotTaken, which check
// shows. Planted failure: the path handed on as the index holds it.
func TestExcludedMasksThePathGitDidNotTake(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	dir := string(root)
	blob := story(t, home, dir, "rev-parse", ":README")
	story(t, home, dir, "-c", "core.protectNTFS=false", "update-index", "--add", "--cacheinfo", "100644,"+blob+",acme/git~1")
	g, err := git.New(git.Config{Git: configtest.Git(t), Home: home, Run: "run-1",
		Say: func(s string) string { return strings.ReplaceAll(s, "acme", "[name]") }})
	if err != nil {
		t.Fatal(err)
	}
	const want = "[name]/git~1"
	for _, fold := range []bool{true, false} {
		_, err := g.Excluded(t.Context(), root, "", []byte("README\n"), fold)
		not, ok := errors.AsType[interface {
			error
			PathNotTaken() string
		}](err)
		if !ok {
			t.Fatalf("fold %t: Excluded = %v; want a path not taken", fold, err)
		}
		if got := not.PathNotTaken(); got != want {
			t.Errorf("fold %t: PathNotTaken = %q, want %q", fold, got, want)
		}
		if said := err.Error(); strings.Contains(said, "acme") || !strings.Contains(said, want) {
			t.Errorf("fold %t: the error says %q, want %q in it and no acme", fold, said, want)
		}
	}
}

// TestExcludedInARepositoryOfSHA256: the files of a repository of 64-digit
// object names are matched as any other's. Planted failure: a repository of
// that format refused before the match.
func TestExcludedInARepositoryOfSHA256(t *testing.T) {
	t.Parallel()
	home, root := fixture(t, nil)
	dir := string(root)
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	story(t, home, dir, "init", "-q", "--object-format=sha256")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	blob := storyIn(t, home, dir, "x", "hash-object", "-w", "--stdin")
	story(t, home, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+",README")
	g := adapter(t, configtest.Git(t), home)
	got, err := g.Excluded(t.Context(), root, "", []byte("README\n"), false)
	if want := []string{"README"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Excluded(README) = %q, %v; want %q", got, err, want)
	}
}

// TestExcludedByExactCaseRunsInTheCLocale: each run of the question holds
// LC_ALL=C, so git folds no letter but ASCII's. Planted failure: a run of it
// under the account's locale.
func TestExcludedByExactCaseRunsInTheCLocale(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	story(t, home, string(root), "config", "core.ignorecase", "true")
	g := adapter(t, configtest.Git(t), home)
	if _, err := g.Excluded(t.Context(), root, "", []byte("README\n"), false); err != nil {
		t.Fatal(err)
	}
	ran := g.Ran()
	for _, r := range ran {
		if !slices.Contains(r.Env, "LC_ALL=C") {
			t.Errorf("the run %s holds no LC_ALL=C", r.Verb)
		}
	}
	if len(ran) == 0 {
		t.Error("no run is recorded")
	}
}

// TestExcludedReadsAClassAsGitDoes: with letters of either case alike, a class
// git does not know, one whose name is in capitals, leaves nothing out; a
// class's name in one pair of brackets is the set of its letters; and a range
// from a small letter to a capital cannot be written without case, which is
// said and not answered. Planted failures: the class's name made small; the
// range written as a to z.
func TestExcludedReadsAClassAsGitDoes(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	g := adapter(t, configtest.Git(t), home)
	for _, c := range []struct {
		patterns string
		want     model.Match
	}{
		{"[[:UPPER:]]EADME\n", model.Match{Files: []string{}}},
		{"[[:upper:]]EADME\n", model.Match{Files: []string{"README"}}},
		{"[:upper:]EADME\n", model.Match{Files: []string{"README"}}},
		{"RE[:upper:]DME\n", model.Match{Files: []string{}}},
		{"[a-Z]*\n", model.Match{Unwritable: true}},
	} {
		got, err := g.ExcludedEach(t.Context(), root, "", [][]byte{[]byte(c.patterns)}, true)
		if want := []model.Match{c.want}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ExcludedEach(%q) = %+v, %v; want %+v", c.patterns, got, err, want)
		}
	}
}
