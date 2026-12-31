package internal

// Every list that only shrinks is held to its text at the merge base with origin/main, not to a number.

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
)

// heldList is the list of the planted repositories.
const heldList = "gate/a-list.txt"

// mainBase is the planted list at the merge base of dir's HEAD with origin/main, or why it cannot be read.
func mainBase(t *testing.T, dir string) (string, string) {
	t.Helper()
	list, why, _ := osListBase(t, dir, heldList)
	return list, why
}

// osListBase is the list in file as it stands at the merge base of HEAD in dir (during a merge, the newer of the
// merge bases of HEAD and MERGE_HEAD) with origin/main, or why it cannot be read: dir is not in git (a tarball),
// the clone is shallow, there is no origin/main or no history in common with it, or the list is not at that
// commit, which the third answer tells apart. git looks no higher than dir's parent, so a tree outside git is not
// read as a repository above it.
//
// also is the other branches of origin the list is held to as well (a list a release branch
// holds before main does): the merge base with each that resolves is a base too, and a base that is an
// ancestor of another is dropped, so the newest holds the list. Two that are not in line both stand, and
// the list is the places either holds (linesInAny): a place is new only where every base lacks it, so a
// merge of main into the release, which brings main's lines, is green. A branch that does not resolve, or shares no history,
// adds no base.
func osListBase(t *testing.T, dir, file string, also ...string) (string, string, bool) {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "the merge base cannot be read: " + err.Error(), false
	}
	ceiling := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(abs)}
	shallow, err := gitTry(t, abs, ceiling, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return "", "the tree is not a git checkout, so the list has no merge base to be held to: " + err.Error(), false
	}
	if shallow != "false" {
		return "", "the clone is shallow, so its merge base with origin/main is not the one main has: fetch the full history", false
	}
	base, err := gitTry(t, abs, ceiling, "merge-base", "HEAD", "refs/remotes/origin/main")
	if err != nil {
		return "", "HEAD has no merge base with origin/main (no origin/main, or no history in common), so the list has none to be held to: " + err.Error(), false
	}
	// During a merge, pre-commit runs before the merge commit exists, so HEAD is still the branch's old tip and
	// its merge base is the old fork point, where a list that main brought in later is not. The
	// commit being made has two parents, so its base is the newer of the two merge bases: the one the other is
	// an ancestor of. A list missing at that base is still red, and outside a merge nothing changes.
	ancestor := func(a, b string) bool {
		_, err := gitTry(t, abs, ceiling, "merge-base", "--is-ancestor", a, b)
		return err == nil
	}
	newer := func(base, ref string) string {
		if _, err := gitTry(t, abs, ceiling, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
			if other, err := gitTry(t, abs, ceiling, "merge-base", "MERGE_HEAD", ref); err == nil && other != base && ancestor(base, other) {
				return other
			}
		}
		return base
	}
	bases, names := []string{newer(base, "refs/remotes/origin/main")}, []string{"origin/main"}
	for _, ref := range also {
		if b, err := gitTry(t, abs, ceiling, "merge-base", "HEAD", ref); err == nil {
			bases, names = append(bases, newer(b, ref)), append(names, strings.TrimPrefix(ref, "refs/remotes/"))
		}
	}
	var lists, missing []string
	for i, b := range bases {
		if slices.Contains(bases[:i], b) || slices.ContainsFunc(bases, func(o string) bool { return o != b && ancestor(b, o) }) {
			continue
		}
		list, err := gitTry(t, abs, ceiling, "show", b+":"+file)
		if err != nil {
			missing = append(missing, file+" is not at the merge base "+b+" with "+names[i]+": "+err.Error())
			continue
		}
		lists = append(lists, list+"\n")
	}
	if len(lists) == 0 {
		return "", strings.Join(missing, "; "), true
	}
	return linesInAny(lists), "", false
}

// linesInAny is the lines any list holds, each place as often as the most hold it, in the order the lists
// first hold them: the first list whole, then what each later one adds. A place is a line's entry as
// parseListed reads it (listedPlace), so two bases that word one place's reason differently hold it once,
// and a list cannot take one more of it by a reworded reason.
func linesInAny(lists []string) string {
	var out strings.Builder
	most := map[string]int{}
	for _, l := range lists {
		here := map[string]int{}
		for line := range strings.Lines(l) {
			place := listedPlace(line)
			if here[place]++; here[place] > most[place] {
				most[place]++
				out.WriteString(line)
			}
		}
	}
	return out.String()
}

// listedPlace is what linesInAny counts a line by: its entry as parseListed reads it, the text before its
// # with the spaces made single, or, for a line with none (a comment, a blank), the line itself, kept
// apart from every entry.
func listedPlace(line string) string {
	entry, _, _ := strings.Cut(line, "#")
	if entry = strings.Join(strings.Fields(entry), " "); entry != "" {
		return entry
	}
	return "\x00" + line
}

// TestAListHasNoBaseWhereGitGivesNone holds the base itself: read at the merge base with origin/main, and
// red, saying why, outside git, with no origin/main, in a shallow clone, and with the list not at the merge base.
// Planted failure: each of those four trees, where a list would otherwise pass with no merge base.
func TestAListHasNoBaseWhereGitGivesNone(t *testing.T) {
	t.Parallel()
	const a, c = "a row\n", "c row\n"
	// The base, in a repository of one commit that holds the list.
	repo := filepath.Join(testenv.TempDir(t), "repo")
	put(t, repo, heldList, []byte(a))
	put(t, repo, "README", []byte("x\n"))
	wideGit(t, repo, "init", "-q")
	gittest.SetConfig(t, repo, "gc.auto", "0")
	gittest.SetConfig(t, repo, "maintenance.auto", "false")
	wideGit(t, repo, "add", "-A")
	wideGit(t, repo, "commit", "-q", "-m", "base")
	baseIs := func(name, dir, want string) {
		t.Helper()
		got, why := mainBase(t, dir)
		switch {
		case want == "" && (why != "" || got != a):
			t.Errorf("%s: the base is %q (%s), want the list %q", name, got, why, a)
		case want != "" && !strings.Contains(why, want):
			t.Errorf("%s: want red saying %q, got the base %q and %q", name, want, got, why)
		}
	}
	baseIs("no origin/main", repo, "HEAD has no merge base with origin/main")
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	baseIs("origin/main at HEAD", repo, "")
	// A branch past origin/main that adds a line is still held to the base.
	put(t, repo, heldList, []byte(a+c))
	wideGit(t, repo, "commit", "-q", "-am", "add")
	baseIs("a branch past origin/main", repo, "")
	baseIs("outside git", testenv.TempDir(t), "the tree is not a git checkout")
	shallow := filepath.Join(testenv.TempDir(t), "shallow")
	wideGit(t, filepath.Dir(shallow), "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(repo), shallow)
	gittest.SetConfig(t, shallow, "gc.auto", "0")
	gittest.SetConfig(t, shallow, "maintenance.auto", "false")
	wideGit(t, shallow, "update-ref", "refs/remotes/origin/main", "HEAD")
	baseIs("a shallow clone", shallow, "the clone is shallow")
	empty := filepath.Join(testenv.TempDir(t), "empty")
	put(t, empty, "README", []byte("x\n"))
	wideGit(t, empty, "init", "-q")
	gittest.SetConfig(t, empty, "gc.auto", "0")
	gittest.SetConfig(t, empty, "maintenance.auto", "false")
	wideGit(t, empty, "add", "-A")
	wideGit(t, empty, "commit", "-q", "-m", "no list")
	wideGit(t, empty, "update-ref", "refs/remotes/origin/main", "HEAD")
	baseIs("the list not at the merge base", empty, heldList+" is not at the merge base")
}

// TestTheBaseOfAMergeIsTheNewerOfItsTwoParentsBases: a branch cut before a
// list existed can merge main without a bypass, and past that merge the base is main's list, whatever a plain
// commit adds to the list.
func TestTheBaseOfAMergeIsTheNewerOfItsTwoParentsBases(t *testing.T) {
	t.Parallel()
	const a, c = "a row\n", "c row\n"
	repo := filepath.Join(testenv.TempDir(t), "repo")
	put(t, repo, "README", []byte("x\n"))
	wideGit(t, repo, "init", "-q", "-b", "main")
	gittest.SetConfig(t, repo, "gc.auto", "0")
	gittest.SetConfig(t, repo, "maintenance.auto", "false")
	wideGit(t, repo, "add", "README")
	wideGit(t, repo, "commit", "-q", "-m", "before the list")
	wideGit(t, repo, "checkout", "-q", "-b", "old")
	put(t, repo, "old.txt", []byte("branch work\n"))
	wideGit(t, repo, "add", "old.txt")
	wideGit(t, repo, "commit", "-q", "-m", "the branch's own commit")
	wideGit(t, repo, "checkout", "-q", "main")
	put(t, repo, heldList, []byte(a))
	wideGit(t, repo, "add", heldList)
	wideGit(t, repo, "commit", "-q", "-m", "main brings the list")
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, repo, "checkout", "-q", "old")

	// The branch before the merge: the list is not at its base, which stays red.
	if got, why := mainBase(t, repo); got != "" || !strings.Contains(why, heldList+" is not at the merge base") {
		t.Errorf("a pre-list branch outside a merge: base %q, %q, want red", got, why)
	}
	// A merge of main into it: the base is main's tip, which holds the list.
	wideGit(t, repo, "merge", "--no-commit", "--no-ff", "refs/remotes/origin/main")
	got, why := mainBase(t, repo)
	if why != "" || got != a {
		t.Fatalf("a merge into a pre-list branch: base %q, %q, want the list %q", got, why, a)
	}
	// A plain commit on a branch that has the list adds a row: the base is the fork point's list.
	wideGit(t, repo, "commit", "-q", "-m", "merge main")
	put(t, repo, heldList, []byte(a+c))
	wideGit(t, repo, "commit", "-q", "-am", "add a row")
	got, why = mainBase(t, repo)
	if why != "" || got != a {
		t.Fatalf("a plain commit past the merge: base %q, %q, want the list %q", got, why, a)
	}
}

// TestAListIsHeldToTheNewestBaseOfMainAndARelease holds the also of osListBase: a list a
// release branch brought in, which main lacks, is held to the merge base with that branch; a base that is
// an ancestor of the other is dropped, so the newer list holds, though the older holds fewer lines; a branch
// that does not resolve leaves main's base alone; two bases not in line hold the lines either has; and a
// place both hold, its reason worded differently in each, is held once.
func TestAListIsHeldToTheNewestBaseOfMainAndARelease(t *testing.T) {
	t.Parallel()
	const list, a, c, d = heldList, "a # one\n", "c # two\n", "d # three\n"
	const rel = "refs/remotes/origin/release-1"
	repo := filepath.Join(testenv.TempDir(t), "repo")
	commit := func(name, file, body string) {
		t.Helper()
		put(t, repo, file, []byte(body))
		wideGit(t, repo, "add", file)
		wideGit(t, repo, "commit", "-q", "-m", name)
	}
	put(t, repo, "README", []byte("x\n"))
	wideGit(t, repo, "init", "-q", "-b", "main")
	gittest.SetConfig(t, repo, "gc.auto", "0")
	gittest.SetConfig(t, repo, "maintenance.auto", "false")
	commit("main, with no list", "README", "x\n")
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, repo, "checkout", "-q", "-b", "release")
	commit("the release brings the list", list, a)
	wideGit(t, repo, "update-ref", rel, "HEAD")
	wideGit(t, repo, "checkout", "-q", "-b", "work")
	commit("the work's own commit", "README", "work\n")
	is := func(name, wantList string, wantMissing bool, also ...string) {
		t.Helper()
		got, why, missing := osListBase(t, repo, list, also...)
		if got != wantList || missing != wantMissing || (why == "") == wantMissing {
			t.Errorf("%s: the base is %q (%q, missing %v), want %q (missing %v)", name, got, why, missing, wantList, wantMissing)
		}
	}
	is("main's base alone, which lacks the list", "", true)
	is("main's and the release's, main's an ancestor", a, false, rel)
	is("a release that does not resolve", "", true, "refs/remotes/origin/release-9")
	// Main takes the release's first list in; the release moves on with a line, and the work takes it in.
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", rel)
	wideGit(t, repo, "checkout", "-q", "release")
	commit("the release adds a line", list, a+c)
	wideGit(t, repo, "update-ref", rel, "HEAD")
	wideGit(t, repo, "checkout", "-q", "work")
	wideGit(t, repo, "merge", "-q", "--no-edit", "release")
	is("main's base alone, an older list", a, false)
	is("main's base an ancestor of the release's, dropped", a+c, false, rel)
	// Two bases not in line: main moves on from the first list with a line of its own, and the work takes
	// main in without its tree.
	wideGit(t, repo, "checkout", "-q", "-b", "newmain", "refs/remotes/origin/main")
	commit("main adds a line of its own", list, a+d)
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, repo, "checkout", "-q", "work")
	wideGit(t, repo, "merge", "-q", "-s", "ours", "--no-edit", "newmain")
	is("two bases not in line, the lines either holds", a+d+c, false, rel)
	is("main's base alone, not in line with the release", a+d, false)
	// The issue's two rows. Main is merged into the release, as pre-commit sees it, with MERGE_HEAD set and
	// the list holding both sides: green, since each line is held by one base. Then a piece cut from the
	// release past that merge adds a line neither list holds: red, since every base lacks it.
	held := func(name, list, base string, want bool) {
		t.Helper()
		lines, _ := parseListed(list)
		was, _ := parseListed(base)
		if got := len(difference(lines, was)) == 0; got != want {
			t.Errorf("%s: the list %q against the base %q is held %v, want %v", name, list, base, got, want)
		}
	}
	wideGit(t, repo, "checkout", "-q", "release")
	wideGit(t, repo, "merge", "-q", "--no-commit", "-s", "ours", "newmain")
	put(t, repo, list, []byte(a+c+d))
	base, why, _ := osListBase(t, repo, list, rel)
	if why != "" {
		t.Fatalf("a merge of main into the release: %s", why)
	}
	held("a merge of main into the release", a+c+d, base, true)
	wideGit(t, repo, "commit", "-q", "-am", "merge main into the release")
	wideGit(t, repo, "update-ref", rel, "HEAD")
	wideGit(t, repo, "checkout", "-q", "-b", "piece")
	const e = "e # four\n"
	commit("a release piece adds a line", list, a+c+d+e)
	base, why, _ = osListBase(t, repo, list, rel)
	if why != "" {
		t.Fatalf("a release piece: %s", why)
	}
	held("a release piece, a line release-1's list lacks", a+c+d+e, base, false)
	held("a release piece, the list as release-1 holds it", a+c+d, base, true)
	// a review case: main rewords a's reason, and a branch of the release takes main in
	// without its tree, so the two bases are not in line and each holds a, worded differently. The union
	// holds the place a once: a list that holds it twice is red, and the list with main's wording is green.
	const aReworded = "a # one, worded again\n"
	wideGit(t, repo, "checkout", "-q", "newmain")
	commit("main rewords a's reason", list, aReworded+d)
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, repo, "checkout", "-q", "-b", "reworded", "release")
	wideGit(t, repo, "merge", "-q", "-s", "ours", "--no-edit", "newmain")
	base, why, _ = osListBase(t, repo, list, rel)
	if why != "" {
		t.Fatalf("a reason reworded on main: %s", why)
	}
	held("two bases that word a's reason differently, the list holding a twice", a+a+c+d, base, false)
	held("two bases that word a's reason differently, the list holding a once", aReworded+c+d, base, true)
}

// TestTheBaseOfAMergeKeepsTheNewerOfTwoBases holds the choice that the base of a merge is
// the newer of its two parents' bases: a branch that has merged a newer main and then merges a branch cut from
// an older main is held to the newer list, so a row main has since removed cannot come back through the merge.
func TestTheBaseOfAMergeKeepsTheNewerOfTwoBases(t *testing.T) {
	t.Parallel()
	const a, b = "a row\n", "b row\n"
	repo := filepath.Join(testenv.TempDir(t), "repo")
	put(t, repo, heldList, []byte(a+b))
	put(t, repo, "README", []byte("x\n"))
	wideGit(t, repo, "init", "-q", "-b", "main")
	gittest.SetConfig(t, repo, "gc.auto", "0")
	gittest.SetConfig(t, repo, "maintenance.auto", "false")
	wideGit(t, repo, "add", "-A")
	wideGit(t, repo, "commit", "-q", "-m", "main has rows a and b")
	older := func(name string) {
		wideGit(t, repo, "checkout", "-q", "-b", name, "main")
		put(t, repo, name+".txt", []byte("work\n"))
		wideGit(t, repo, "add", name+".txt")
		wideGit(t, repo, "commit", "-q", "-m", name+" work")
		wideGit(t, repo, "checkout", "-q", "main")
	}
	older("first")
	older("second") // cut from the older main, which still has row b
	put(t, repo, heldList, []byte(a))
	wideGit(t, repo, "commit", "-q", "-am", "main removes row b")
	wideGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, repo, "checkout", "-q", "first")
	wideGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge the newer main", "refs/remotes/origin/main")
	// The branch that merged the newer main merges the one cut from the older: the base is the newer list.
	wideGit(t, repo, "merge", "--no-commit", "--no-ff", "second")
	got, why := mainBase(t, repo)
	if why != "" || got != a {
		t.Fatalf("a merge of an older branch into one that has the newer main: base %q, %q, want the newer list %q", got, why, a)
	}
}
