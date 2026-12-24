package git_test

import (
	"reflect"
	"slices"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// TestExcludedByExactCaseIsTheSameWhateverIgnoreCaseSays: in a repository
// whose own config says core.ignorecase=true, and in one that says false, a
// question by exact case is answered by exact case. Planted failure: the
// paths and patterns handed to git as they are.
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

// TestExcludedByExactCaseRefusesWhatItCannotSpell: where core.ignorecase is
// true, a named class, a range over capitals' bounds and a control byte are
// errors, never answers. Planted failure: one of the three let through.
func TestExcludedByExactCaseRefusesWhatItCannotSpell(t *testing.T) {
	t.Parallel()
	home, root := makeHistory(t, contracttest.TheHistory())
	story(t, home, string(root), "config", "core.ignorecase", "true")
	g := adapter(t, configtest.Git(t), home)
	for _, patterns := range []string{"[[:upper:]]*\n", "[A-z]*\n", "a\x01\n", "[\t-/]*\n", "[\v-/]*\n"} {
		if got, err := g.Excluded(t.Context(), root, "", []byte(patterns), false); err == nil {
			t.Errorf("Excluded(%q) by exact case = %q, nil; want an error", patterns, got)
		}
	}
}

// TestExcludedAnswersEveryFileOfOneSpelling: two files of the index that
// differ by case alone are both answered. Planted failure: one path mapped
// back.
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
// mixed range and a file beside a folder of its spelling are errors, and by
// exact case where core.ignorecase is true so is a path with a control byte.
// Planted failure: one of them answered.
func TestExcludedRefusesWhatItCannotMatch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		adds     []string
		patterns string
		fold     bool
	}{
		"a mixed range":              {nil, "[A-z]*\n", true},
		"a range that ends at a [":   {nil, "[A-[:alpha:]*\n", true},
		"a file beside a folder":     {[]string{"docs", "Docs/x"}, "x\n", true},
		"a path with a control byte": {[]string{"a\x01b"}, "x\n", false},
	} {
		home, root := makeHistory(t, contracttest.TheHistory())
		dir := string(root)
		story(t, home, dir, "config", "core.ignorecase", "true")
		blob := story(t, home, dir, "rev-parse", ":README")
		for _, p := range c.adds {
			story(t, home, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+p)
		}
		g := adapter(t, configtest.Git(t), home)
		if got, err := g.Excluded(t.Context(), root, "", []byte(c.patterns), c.fold); err == nil {
			t.Errorf("%s: Excluded = %q, nil; want an error", name, got)
		}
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
