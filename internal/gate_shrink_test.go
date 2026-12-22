package internal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
// merge base does not hold, or why there is no base to hold it to.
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
	var out []string
	for _, x := range difference(entries(file, string(list)), entries(file, base)) {
		out = append(out, x+": is in "+file+" and not in the list at the merge base; the list only shrinks, so fix what it would excuse instead")
	}
	return out
}

// readsNothing is why the lists of the tree at dir were held to nothing but
// themselves, or "": with HEAD on origin/main the merge base is HEAD, so no
// commit of a branch is read, only what is not committed yet.
func readsNothing(t *testing.T, dir string) string {
	t.Helper()
	if _, err := gitTry(t, dir, nil, "merge-base", "--is-ancestor", "HEAD", "refs/remotes/origin/main"); err != nil {
		return ""
	}
	return "read nothing of a branch: HEAD is on origin/main, so the merge base is HEAD itself"
}

// TestTheGateListsOnlyShrink: an entry added to one of the lists, or moved or
// respelled, is red, whatever a count beside it says. With no merge base to
// read (a shallow clone, no origin/main) it is red and says why; on main
// itself, with nothing added, it is skipped and says that it read nothing.
func TestTheGateListsOnlyShrink(t *testing.T) {
	t.Parallel()
	for _, file := range shrinking() {
		for _, f := range listGrown(t, root, file) {
			t.Error(f)
		}
	}
	if why := readsNothing(t, root); why != "" && !t.Failed() {
		t.Skip(why)
	}
}

func TestAGrownGateListIsRed(t *testing.T) {
	t.Parallel()
	for _, file := range shrinking() {
		const a, b = "x/a.maxA", "x/b.maxB"
		dir := t.TempDir()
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
		mustGit(t, dir, "add", ".")
		mustGit(t, dir, "commit", "--quiet", "-m", "base")
		mustGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		if readsNothing(t, dir) == "" {
			t.Errorf("%s with HEAD on origin/main: not said to read nothing", file)
		}
		mustGit(t, dir, "commit", "--quiet", "--allow-empty", "-m", "a branch")
		if why := readsNothing(t, dir); why != "" {
			t.Errorf("%s on a branch: %s", file, why)
		}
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
	}
}
