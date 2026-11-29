package internal

// hooks/ held to its allowlist: task hooks points core.hooksPath at
// hooks/, so a worktree add, a merge or a rebase at a pull request's sha runs that pull request's own
// hooks. Until the fix that stops that, a change to hooks/ must be loud: gate/hooks.allow names each
// file hooks/ may hold with its sha256, and the push member gate-lists holds the tree to it. The test
// runs after a checkout, so it cannot stop a hook that runs on the checkout itself; it catches the
// change at the push, in review and at landing.

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/digest"
)

// hooksAllowFile is the allowlist: comment lines, then one line a file, its path under hooks/ and its
// digest in the prefixed form of internal/digest.
const hooksAllowFile = "gate/hooks.allow"

// hooksDir is the folder core.hooksPath names.
const hooksDir = "hooks"

// hookAllowed is the allowlist's text read as path to digest, or the lines that do not read: a line that
// is not two fields, a digest not in the prefixed form, a path twice or a list of no file.
func hookAllowed(text string) (map[string]string, []string) {
	allowed := map[string]string{}
	var bad []string
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		switch {
		case len(f) != 2:
			bad = append(bad, fmt.Sprintf("%s:%d is not a path and a digest: %q", hooksAllowFile, i+1, l))
		case !isPrefixedDigest(f[1]):
			bad = append(bad, fmt.Sprintf("%s:%d holds %q for %s, not %s and 64 lower-case hex digits", hooksAllowFile, i+1, f[1], f[0], digest.Prefix))
		case allowed[f[0]] != "":
			bad = append(bad, fmt.Sprintf("%s:%d names %s a second time", hooksAllowFile, i+1, f[0]))
		default:
			allowed[f[0]] = f[1]
		}
	}
	if len(allowed) == 0 && len(bad) == 0 {
		bad = append(bad, hooksAllowFile+" names no file, and hooks/ holds the two hooks task hooks arms")
	}
	return allowed, bad
}

// isPrefixedDigest is whether s is digest.Prefix and 64 lower-case hex digits.
func isPrefixedDigest(s string) bool {
	h, ok := strings.CutPrefix(s, digest.Prefix)
	return ok && len(h) == 64 && strings.Trim(h, "0123456789abcdef") == ""
}

// hooksAllowProblems holds files, each file of hooks/ by its path under it and its bytes, and odd, each
// entry of hooks/ that is no regular file nor folder (a link, a pipe), to the allowlist's text. Each
// problem names its file: one the list lacks, one the list names that is gone, one whose digest is not
// its line's, and every odd entry, since git would run a link to anywhere.
func hooksAllowProblems(files map[string][]byte, odd []string, allow string) []string {
	allowed, bad := hookAllowed(allow)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		got := digest.Prefixed(files[name])
		switch want, ok := allowed[name]; {
		case !ok:
			bad = append(bad, fmt.Sprintf("%s/%s is added: %s does not name it (its digest is %s); a change to hooks/ needs the gate lead's ruling, and its line in the same change", hooksDir, name, hooksAllowFile, got))
		case got != want:
			bad = append(bad, fmt.Sprintf("%s/%s is changed: it is %s and %s holds %s; a change to hooks/ needs the gate lead's ruling, and its line in the same change", hooksDir, name, got, hooksAllowFile, want))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(allowed)) {
		if _, ok := files[name]; !ok {
			bad = append(bad, fmt.Sprintf("%s/%s is removed: %s names it and the tree does not hold it; take its line off in the same change", hooksDir, name, hooksAllowFile))
		}
	}
	for _, name := range odd {
		bad = append(bad, fmt.Sprintf("%s/%s is no regular file: git runs what a link points at, so hooks/ holds regular files alone", hooksDir, name))
	}
	return bad
}

// hooksInTree is every file under dir by its slash path under it, with its bytes, and every entry that
// is neither a regular file nor a folder. It reads the disk, not git's index: core.hooksPath runs what
// the checkout holds, an untracked file included. It reads hooks/ alone and skips no folder in it, not
// even one named node_modules: a file anywhere under hooks/ is one a hook can run.
func hooksInTree(t *testing.T, dir string) (map[string][]byte, []string) {
	t.Helper()
	files := map[string][]byte{}
	var odd []string
	var under func(rel string)
	under = func(rel string) {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := path.Join(rel, e.Name())
			switch {
			case e.IsDir():
				under(name)
			case e.Type().IsRegular():
				data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				files[name] = data
			default:
				odd = append(odd, name)
			}
		}
	}
	under(".")
	return files, odd
}

// TestHooksHoldToTheAllowlist holds the tree's hooks/ to gate/hooks.allow, red on each file added,
// removed or changed against it, naming the file. It reads every file of hooks/ and the folders' lists,
// so Go's test cache replays it only while none of them moved.
func TestHooksHoldToTheAllowlist(t *testing.T) {
	t.Parallel()
	files, odd := hooksInTree(t, filepath.Join(root, hooksDir))
	for _, p := range hooksAllowProblems(files, odd, read(t, hooksAllowFile)) {
		t.Error(p)
	}
}

// TestAChangedHookIsRedAgainstTheAllowlist plants each change the test exists for, in a hooks/ of the
// test's own built from the tree's: a new file, a changed byte in an existing hook, a hook removed, a
// file in a folder under hooks/ and a link in place of a hook. The clean control, the copy as it is, is
// green against the tree's allowlist; so is each plant once its line is written, and a malformed list
// is red whatever hooks/ holds.
func TestAChangedHookIsRedAgainstTheAllowlist(t *testing.T) {
	t.Parallel()
	allow := read(t, hooksAllowFile)
	tree, odd := hooksInTree(t, filepath.Join(root, hooksDir))
	if len(odd) != 0 || len(tree) == 0 {
		t.Fatalf("the tree's hooks/ is no clean control: files %d, odd %v", len(tree), odd)
	}
	names := slices.Sorted(maps.Keys(tree))
	copyTo := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		for n, b := range tree {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(n)), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	check := func(t *testing.T, dir, allow string) string {
		t.Helper()
		files, odd := hooksInTree(t, dir)
		return strings.Join(hooksAllowProblems(files, odd, allow), "\n")
	}

	if got := check(t, copyTo(t), allow); got != "" {
		t.Fatalf("the clean control is red:\n%s", got)
	}

	first := names[0]
	changed := append(append([]byte{}, tree[first]...), '\n')
	for name, plant := range map[string]struct {
		edit func(t *testing.T, dir string)
		want []string
		line string // the allowlist line that makes the plant green, when there is one
	}{
		"a new file": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "post-checkout"), []byte("echo planted\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/post-checkout is added", digest.Prefixed([]byte("echo planted\n"))},
			line: "post-checkout " + digest.Prefixed([]byte("echo planted\n")),
		},
		"a changed byte": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, first), changed, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/" + first + " is changed", digest.Prefixed(changed), digest.Prefixed(tree[first])},
		},
		"a hook removed": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, first)); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/" + first + " is removed"},
		},
		"a file in a folder": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "lib", "run.sh"), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/lib/run.sh is added"},
			line: "lib/run.sh " + digest.Prefixed([]byte("x")),
		},
		"a link in place of a hook": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, first)); err != nil {
					t.Fatal(err)
				}
				testenv.Link(t, names[len(names)-1], filepath.Join(dir, first))
			},
			want: []string{"hooks/" + first + " is no regular file", "hooks/" + first + " is removed"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := copyTo(t)
			plant.edit(t, dir)
			got := check(t, dir, allow)
			if got == "" {
				t.Fatalf("%s is green against the allowlist", name)
			}
			for _, w := range plant.want {
				if !strings.Contains(got, w) {
					t.Errorf("%s says:\n%s\nwant %q in it", name, got, w)
				}
			}
			if plant.line != "" {
				if again := check(t, dir, allow+plant.line+"\n"); again != "" {
					t.Errorf("%s with its line written is still red:\n%s", name, again)
				}
			}
		})
	}

	// Each malformed list is the whole list for the copy, every hook named rightly, with one line broken:
	// so the parser's own line is what makes it red, and each case asserts that line.
	whole := func(broken string) string {
		var b strings.Builder
		for _, n := range names {
			if n == first {
				b.WriteString(broken + "\n")
				continue
			}
			b.WriteString(n + " " + digest.Prefixed(tree[n]) + "\n")
		}
		return b.String()
	}
	line := first + " " + digest.Prefixed(tree[first])
	if got := check(t, copyTo(t), whole(line)); got != "" {
		t.Fatalf("the whole list, unbroken, is red:\n%s", got)
	}
	notDigest := "not " + digest.Prefix + " and 64 lower-case hex digits"
	for name, c := range map[string]struct{ list, want string }{
		"no line":        {"# only a comment\n", hooksAllowFile + " names no file"},
		"one field":      {whole(first), "is not a path and a digest"},
		"a short digest": {whole(first + " " + digest.Prefix + "abcd"), notDigest},
		"no prefix":      {whole(first + " " + digest.Hex(tree[first])), notDigest},
		"upper-case hex": {whole(first + " " + digest.Prefix + strings.ToUpper(digest.Hex(tree[first]))), notDigest},
		"a path twice":   {whole(line) + line + "\n", "names " + first + " a second time"},
		"three fields":   {whole(line + " extra"), "is not a path and a digest"},
	} {
		if got := check(t, copyTo(t), c.list); !strings.Contains(got, c.want) {
			t.Errorf("an allowlist with %s says:\n%s\nwant %q in it", name, got, c.want)
		}
	}
}
