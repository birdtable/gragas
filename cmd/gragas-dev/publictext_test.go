package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/scan"
)

// TestPublicTextStartsTheCountAndOnlyEverLowersIt: with no count file the
// scan is red, and its apply starts the count at what the tree holds; a hit
// more is red and the apply leaves the count as it was; hits fewer are green
// and the apply lowers the count to them, and a hit that comes back after
// that is red, never counted anew.
func TestPublicTextStartsTheCountAndOnlyEverLowersIt(t *testing.T) {
	t.Parallel()
	dir := scanRepo(t)
	hit := "see owner/repo" + "#" + "12" + "\n"
	put(t, dir, "a.md", hit+hit)
	gitIn(t, dir, "add", "a.md")
	file := filepath.Join(dir, filepath.FromSlash(scan.PublicTextFile))
	read := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			return ""
		}
		return string(b)
	}
	scanWith := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := runScan(t.Context(), func(string) (string, bool) { return "", false }, os.Environ(), append([]string{"public-text", "-C", dir}, args...), &out, &errb)
		return code, out.String() + errb.String()
	}

	if code, _ := scanWith(); code != exitFailed || read() != "" {
		t.Fatalf("no count file: exit %d, file %q: want red and no file written", code, read())
	}
	if code, out := scanWith("--apply"); code != exitDone || !strings.Contains(read(), "count a.md 2\n") {
		t.Fatalf("the start: exit %d, file %q, output %q: want green and a.md counted at 2", code, read(), out)
	}
	if code, out := scanWith(); code != exitDone || strings.Contains(out, "under the count") {
		t.Fatalf("at the count: exit %d, output %q: want green", code, out)
	}

	put(t, dir, "a.md", hit+hit+hit)
	before := read()
	if code, out := scanWith("--apply"); code != exitFailed || read() != before || !strings.Contains(out, "a.md:3: tracker-number") {
		t.Fatalf("a hit more: exit %d, file changed %v, output %q: want red naming the line, and the count kept", code, read() != before, out)
	}

	put(t, dir, "a.md", hit)
	if code, out := scanWith(); code != exitDone || !strings.Contains(out, "run with --apply to lower it") || read() != before {
		t.Fatalf("a hit fewer: exit %d, output %q: want green, a note, and the file as it was", code, out)
	}
	if code, _ := scanWith("--apply"); code != exitDone || !strings.Contains(read(), "count a.md 1\n") {
		t.Fatalf("lowered: file %q: want a.md at 1", read())
	}

	put(t, dir, "a.md", "clean\n")
	if code, _ := scanWith("--apply"); code != exitDone || strings.Contains(read(), "a.md") {
		t.Fatalf("clean: file %q: want a.md out of the count", read())
	}
	put(t, dir, "a.md", hit)
	if code, _ := scanWith("--apply"); code != exitFailed || strings.Contains(read(), "a.md") {
		t.Fatalf("a hit back after a clean file: exit %d, file %q: want red, and no count for it", code, read())
	}
}

// TestPublicTextPrintsEveryHitWithList: --list prints each hit by file and
// line, also those under a count.
func TestPublicTextPrintsEveryHitWithList(t *testing.T) {
	t.Parallel()
	dir := scanRepo(t)
	put(t, dir, "a.md", "one\nGD"+"-"+"3\n")
	put(t, dir, scan.PublicTextFile, "count a.md 1\n")
	gitIn(t, dir, "add", "a.md", scan.PublicTextFile)
	var out, errb bytes.Buffer
	code := runScan(t.Context(), func(string) (string, bool) { return "", false }, os.Environ(), []string{"public-text", "--list", "-C", dir}, &out, &errb)
	if code != exitDone || !strings.Contains(out.String(), "  a.md:2: decision-id\n") {
		t.Errorf("exit %d, output %q, errors %q: want green and the hit listed", code, out.String(), errb.String())
	}
}

// TestPublicTextNeverPrintsNorWritesAWordOfThePrivateList: a folder named by
// a word of the list holds a hit; --list and --apply print its path masked,
// and the count file is not written while the word is in the tree.
func TestPublicTextNeverPrintsNorWritesAWordOfThePrivateList(t *testing.T) {
	t.Parallel()
	word := "zorble" + "flax"
	hashes, err := scan.NameHashes(word)
	if err != nil {
		t.Fatal(err)
	}
	listFile := filepath.Join(t.TempDir(), "hashes.txt")
	if err := os.WriteFile(listFile, []byte(strings.Join(hashes, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := scanRepo(t)
	put(t, dir, word+"/a.md", "(#"+"12)\n")
	gitIn(t, dir, "add", word+"/a.md")
	env := func(k string) (string, bool) {
		if k == scan.NamesHashesVar {
			return listFile, true
		}
		return os.LookupEnv(k)
	}
	var out, errb bytes.Buffer
	code := runScan(t.Context(), env, os.Environ(), []string{"public-text", "--apply", "--list", "-C", dir}, &out, &errb)
	all := out.String() + errb.String()
	if strings.Contains(strings.ToLower(all), word) {
		t.Errorf("the word is printed: %s", all)
	}
	if code != exitFailed || !strings.Contains(all, "  <name>/a.md:1: tracker-number") || !strings.Contains(all, "not written") {
		t.Errorf("exit %d, output %q: want red, the hit listed with its path masked, and the file not written", code, all)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(scan.PublicTextFile))); err == nil {
		t.Errorf("%s was written while the tree holds a word of the list", scan.PublicTextFile)
	}
}

// TestTheNamesScanRefusesPublicTextsFlags: --apply and --list are
// public-text's, and the names scan refuses each rather than ignore it.
func TestTheNamesScanRefusesPublicTextsFlags(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--apply", "--list"} {
		var out, errb bytes.Buffer
		code := runScan(t.Context(), func(string) (string, bool) { return "", false }, os.Environ(), []string{"names", flag, "-C", t.TempDir()}, &out, &errb)
		if code != exitUsage || !strings.Contains(errb.String(), "the names scan takes neither") {
			t.Errorf("names %s: exit %d, errors %q: want a usage refusal", flag, code, errb.String())
		}
	}
}

// TestPublicTextWritesNoCountAfterAnError: a list that cannot be read is an
// error, not a judged tree, and --apply leaves the count file as it was.
func TestPublicTextWritesNoCountAfterAnError(t *testing.T) {
	t.Parallel()
	dir := scanRepo(t)
	put(t, dir, "a.md", "(#"+"12)\n")
	put(t, dir, scan.PublicTextFile, "count a.md 1\n")
	gitIn(t, dir, "add", "a.md", scan.PublicTextFile)
	gone := filepath.Join(t.TempDir(), "no-such-list")
	env := func(k string) (string, bool) {
		if k == scan.NamesHashesVar {
			return gone, true
		}
		return os.LookupEnv(k)
	}
	var out, errb bytes.Buffer
	code := runScan(t.Context(), env, os.Environ(), []string{"public-text", "--apply", "-C", dir}, &out, &errb)
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(scan.PublicTextFile)))
	if code != exitFailed || err != nil || string(got) != "count a.md 1\n" {
		t.Errorf("exit %d, file %q, %v, output %q: want red and the count file as it was", code, got, err, out.String()+errb.String())
	}
}
