package pathglob_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/pathglob"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

func match(t *testing.T, glob, path string) bool {
	t.Helper()
	g, err := pathglob.Parse(glob)
	if err != nil {
		t.Fatalf("Parse(%q) = %v", glob, err)
	}
	return g.Match(path)
}

// TestAGlobHasStarQuestionAndDoubleStarOnlyMatchedCaseExact: the rows of the
// old read-glob matcher, kept unchanged, and the rows of the tag matchers:
// * within a part, ? one character, ** any number of folders, none included,
// case exact, a root file named by **/ or by its name alone. Planted: folding
// case (the case row red), ** taking one folder at least (the none row red),
// * crossing a slash (the part row red).
//
// The rulebook's checkers/rulebook-checks/test/rules.test.mjs holds a copy of
// the rows of this file: one that changes here changes there.
func TestAGlobHasStarQuestionAndDoubleStarOnlyMatchedCaseExact(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"c.json", "C.JSON", false},
		{"*.json", "a.json", true},
		{"*.json", "ab.json", true},
		{"*.json", "x/a.json", false},
		{"a?.json", "ab.json", true},
		{"a?.json", "a.json", false},
		{"**/a.json", "a.json", true},
		{"**/a.json", "x/a.json", true},
		{"**/a.json", "x/y/a.json", true},
		{"x/*", "x/a.json", true},
		{"x/*", "x/y/a.json", false},
		{"z/**/*.json", "z/a.json", true},
		{"o/**/*.json", "o/x/a.json", true},
		{"w/**/*.json", "w/x/y/a.json", true},
		{"q/a?b.json", "q/a/b.json", false},
		{"t/*", "t/.x", true},
		{"*.toml", "a.json", false},
		{"**/go.mod", "go.mod", true},
		{"**/go.mod", "svc/api/go.mod", true},
		{"*.go", "a/b/c.go", false},
		{"**/*.go", "a/b/c.go", true},
		{"**/*.go", "c.go", true},
		{"a/**", "a/b/c", true},
		{"a/**", "a", true},
		{"a/**", "ab/c", false},
	} {
		if got := match(t, c.glob, c.path); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}

// TestAGlobOutsideTheGrammarIsRefused: an empty glob, [, ], {, } or a
// backslash, and a ** beside other characters are refused, matching ErrGlob,
// and the zero Glob matches nothing. Planted: Parse judging nothing (every row
// red).
func TestAGlobOutsideTheGrammarIsRefused(t *testing.T) {
	t.Parallel()
	for _, g := range []string{"", "[ab].json", "{a,b}.json", "x/a\\.json", "**.json", "x/a**", "q/a**b.json"} {
		if _, err := pathglob.Parse(g); !errors.Is(err, pathglob.ErrGlob) {
			t.Errorf("Parse(%q) = %v, want ErrGlob", g, err)
		}
	}
	if (pathglob.Glob{}).Match("") {
		t.Error("the zero Glob matched")
	}
}

// TestAGlobOfManyStarsEndsAtOnce: many stars against a long name and many **
// against a deep path that matches nothing end, and the same globs that end on
// the name match it. A hang is the red: the test binary's own timeout ends it,
// and no clock is read here. Planted: every split tried at each * or ** (the
// rows never end).
func TestAGlobOfManyStarsEndsAtOnce(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 200)
	deep := strings.Repeat("a/", 40) + "c"
	stars := strings.Repeat("*a", 16)
	doubles := strings.Repeat("**/a/", 12)
	got := [4]bool{match(t, stars+"b", long), match(t, stars, long), match(t, doubles+"b", deep), match(t, doubles+"c", deep)}
	if want := [4]bool{false, true, false, true}; got != want {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// TestTheRootAndAFolderMatchAsTheirGlobsSayThem holds the four forms on which
// doublestar's own answer is not the grammar's: the root unit "" is matched by
// a glob of ** alone and by no other, a trailing /** holds the folder it opens,
// and a part is never empty.
func TestTheRootAndAFolderMatchAsTheirGlobsSayThem(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		name, glob, path string
		want             bool
	}{
		{"* is no root", "*", "", false},
		{"? is no root", "?", "", false},
		{"** is the root", "**", "", true},
		{"**/** is the root", "**/**", "", true},
		{"a name is no root", "gen", "", false},
		{"a folder glob holds its folder", "gen*/**", "gen", true},
		{"a folder glob holds the folder below", "gen*/**", "gen/x/y.go", true},
		{"a folder glob keeps its name", "gen*/**", "other", false},
		{"/** after ** holds the root", "**/gen/**", "gen", true},
	} {
		if got := match(t, r.glob, r.path); got != r.want {
			t.Errorf("%s: %q matches %q = %v, want %v", r.name, r.glob, r.path, got, r.want)
		}
	}
	for _, g := range []string{"a//b", "/a", "a/", "//"} {
		if _, err := pathglob.Parse(g); !errors.Is(err, pathglob.ErrGlob) {
			t.Errorf("Parse(%q) = %v, want it to match ErrGlob: a part is never empty", g, err)
		}
	}
}

func TestMatchesParsesAndMatchesInOneCall(t *testing.T) {
	t.Parallel()
	if ok, err := pathglob.Matches("*.journal", "a.journal"); err != nil || !ok {
		t.Errorf("Matches(*.journal, a.journal) = %v, %v", ok, err)
	}
	if _, err := pathglob.Matches("[a]", "a"); !errors.Is(err, pathglob.ErrGlob) {
		t.Errorf("Matches([a], a) err = %v, want ErrGlob", err)
	}
}
