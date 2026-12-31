package internal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// shrinking are the lists of gate/ read against the list at the merge base.
func shrinking() []string {
	return []string{"gate/caps-owed.txt", "gate/prose-durations.txt", "gate/serial-packages.txt"}
}

// entries are the entries of the list file: each line that is not blank or a
// comment. A cap's line is its name, without the reason after it; a line of
// prose is whole, since it may itself hold a "#".
func entries(file, list string) []string {
	var out []string
	for l := range strings.SplitSeq(list, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if file == "gate/caps-owed.txt" {
			l, _, _ = strings.Cut(l, "  # ")
		}
		out = append(out, strings.TrimSpace(l))
	}
	return out
}

// listGrown is each entry of file, in the tree at dir, that the list at the
// merge base does not hold, or why there is no base to hold it to. With HEAD
// on origin/main the merge base is HEAD itself, which would hold the list to
// nothing but itself: the list is then read against HEAD's first parent, so
// what the newest commit added is red.
func listGrown(t *testing.T, dir, file string) []string {
	t.Helper()
	list, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	base, why, _ := osListBase(t, dir, file, "refs/remotes/origin/release-1")
	if why != "" {
		return []string{why}
	}
	if _, err := gitTry(t, dir, nil, "merge-base", "--is-ancestor", "HEAD", "refs/remotes/origin/main"); err == nil {
		if base, err = gitTry(t, dir, nil, "show", "HEAD^:"+file); err != nil {
			return []string{file + ": read nothing: HEAD is on origin/main, and the list cannot be read at its first parent: " + err.Error()}
		}
	}
	var out []string
	for _, x := range difference(entries(file, string(list)), entries(file, base)) {
		out = append(out, x+": is in "+file+" and not in the list at the merge base; the list only shrinks, so fix what it would excuse instead")
	}
	return out
}

// TestTheGateListsOnlyShrink: an entry added to one of the lists, or moved or
// respelled, is red, whatever a count beside it says. With no merge base to
// read (a shallow clone, no origin/main) it is red and says why.
func TestTheGateListsOnlyShrink(t *testing.T) {
	t.Parallel()
	for _, file := range shrinking() {
		for _, f := range listGrown(t, root, file) {
			t.Error(f)
		}
	}
}

func TestAGrownGateListIsRed(t *testing.T) {
	t.Parallel()
	for _, file := range shrinking() {
		const a, b = "x/a.maxA", "x/b.maxB"
		dir := testenv.TempDir(t)
		write := func(lines ...string) {
			p := filepath.Join(dir, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("# a list\n"+strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(a, b)
		if got := listGrown(t, dir, file); len(got) != 1 || !strings.Contains(got[0], "merge base") {
			t.Errorf("%s with no merge base: %q", file, got)
		}
		mustGit(t, dir, "init", "--quiet", "--initial-branch=main")
		gittest.SetConfig(t, dir, "gc.auto", "0")
		gittest.SetConfig(t, dir, "maintenance.auto", "false")
		mustGit(t, dir, "add", ".")
		mustGit(t, dir, "commit", "--quiet", "-m", "base")
		mustGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		if got := listGrown(t, dir, file); len(got) != 1 || !strings.Contains(got[0], "read nothing") {
			t.Errorf("%s on origin/main with no parent: %q", file, got)
		}
		mustGit(t, dir, "commit", "--quiet", "--allow-empty", "-m", "a branch")
		for _, tc := range []struct {
			name  string
			lines []string
			want  []string
		}{
			{"as the base", []string{a, b}, nil},
			{"an entry gone", []string{a}, nil},
			{"an entry added", []string{a, b, "x/c.maxC"}, []string{"x/c.maxC"}},
			{"an entry repeated", []string{a, a, b}, []string{a}},
			{"an entry moved", []string{a, "y/b.maxB"}, []string{"y/b.maxB"}},
			{"an entry respelled", []string{a, "x/b.maxb"}, []string{"x/b.maxb"}},
		} {
			write(tc.lines...)
			got := listGrown(t, dir, file)
			if !slices.EqualFunc(got, tc.want, func(g, w string) bool { return strings.HasPrefix(g, w+": is in "+file) }) {
				t.Errorf("%s, %s: %q, want %q", file, tc.name, got, tc.want)
			}
		}
		// On main itself the newest commit is read, though the merge base is HEAD.
		write(a, b, "x/c.maxC")
		mustGit(t, dir, "commit", "--quiet", "-am", "grown")
		mustGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		if got := listGrown(t, dir, file); len(got) != 1 || !strings.HasPrefix(got[0], "x/c.maxC: is in "+file) {
			t.Errorf("%s, grown by the newest commit of main: %q", file, got)
		}
	}
}
