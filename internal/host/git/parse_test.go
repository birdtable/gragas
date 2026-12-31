package git

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-gitrun/gitrun"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/model"
)

// A commit's object name and a blob's, for the seeds.
const (
	seedCommit = "0123456789abcdef0123456789abcdef01234567"
	seedBlob   = "89abcdef0123456789abcdef0123456789abcdef"
)

// heldPath fails t when p is a path the readers should never answer.
func heldPath(t *testing.T, p string) {
	t.Helper()
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsFunc(p, unicode.IsControl) || strings.Contains(p, `\`) {
		t.Fatalf("a path %q is empty, absolute, or holds a control character or a backslash", p)
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			t.Fatalf("a path %q has the part %q", p, part)
		}
	}
}

// heldOID fails t when s is not 40 or 64 lower-case hex digits.
func heldOID(t *testing.T, s string) {
	t.Helper()
	if len(s) != 40 && len(s) != 64 || strings.Trim(s, "0123456789abcdef") != "" {
		t.Fatalf("an object name %q is not 40 or 64 hex digits", s)
	}
}

// FuzzParseTree (tests.generated.1): whatever ls-tree prints, the reader
// does not panic, and each file it answers has a held path, an object name
// and a size of zero or more, each path after the one before it in git's
// order.
func FuzzParseTree(f *testing.F) {
	for _, seed := range []string{
		"100644 blob " + seedBlob + " 2\ta\x00100755 blob " + seedBlob + " 10\td/run.sh\x00",
		"120000 blob " + seedBlob + " 1\tlink\x00160000 commit " + seedCommit + " -\tsub\x00",
		"",
		"100644 blob " + seedBlob + " 2\ta",
		"100644 blob " + seedBlob + " 2\t../x\x00",
		"100644 blob " + seedBlob + " 2\t.git/config\x00",
		"100644 blob " + seedBlob + " 2\ta\x1b[31m\x00",
		"100644 blob " + seedBlob + " -1\ta\x00",
		"100644 blob " + seedBlob + " 02\ta\x00",
		"040000 tree " + seedBlob + " -\td\x00",
		"100644 commit " + seedBlob + " 2\ta\x00",
		"100644 blob " + seedBlob + strings.Repeat("0", 24) + " 2\ta\x00100644 blob " + seedBlob + " 2\tb\x00",
		"100644 blob " + strings.ToUpper(seedBlob) + " 2\ta\x00",
		"100644 blob " + seedBlob + " 2\t\xff\x00",
		"100644 blob " + seedBlob + " 2\tzz\x00120000 blob " + seedBlob + " 1\tld\x00",
		"100644 blob " + seedBlob + " 2\ta\x00100644 blob " + seedBlob + " 2\ta\x00",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, out []byte) {
		files, err := parseTree(nil, out)
		if err != nil {
			if files != nil {
				t.Fatalf("files %+v beside %v", files, err)
			}
			return
		}
		for i, e := range files {
			heldPath(t, e.path)
			heldOID(t, e.oid.text)
			if e.size < 0 {
				t.Fatalf("a size %d", e.size)
			}
			if i > 0 && files[i-1].path >= e.path {
				t.Fatalf("%q after %q, out of git's order", e.path, files[i-1].path)
			}
		}
	})
}

// FuzzParseRev (tests.generated.1): whatever a caller hands as a rev, the
// check does not panic, and a rev it passes cannot be read as an option or
// as more than a name, and passes again at the slot.
func FuzzParseRev(f *testing.F) {
	for _, seed := range []string{
		"v1", "main", "release/v1.2", seedCommit, "-n", "--output=x", "v1..v2", "v1^", "v1~1", "HEAD@{1}", "v1:a",
		":/x", "a b", "a\x00b", "/abs", ".hidden", "x.lock", "x/", "a//b", "a/.b", "\x1b[31m", "é",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := parseRev(s)
		if err != nil {
			return
		}
		if v.text != s || v.kind != kindRev || !slotTakes(v) {
			t.Fatalf("parseRev(%q) = %+v", s, v)
		}
		if strings.HasPrefix(s, "-") || strings.ContainsAny(s, " \t\n\x00:^~?*[\\") || strings.Contains(s, "..") || strings.Contains(s, "@{") {
			t.Fatalf("the rev %q passed and could be read as more than a name", s)
		}
		if strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII || unicode.IsControl(r) }) {
			t.Fatalf("the rev %q passed with a byte that is not printable ASCII", s)
		}
	})
}

// FuzzParsePath (tests.generated.1): whatever path a setting or a caller
// hands, the check does not panic, and a path it passes is absolute,
// clean, UTF-8 and free of control characters, and passes again.
func FuzzParsePath(f *testing.F) {
	for _, seed := range []string{
		"/work/scratch/git", "/", "relative", "/a/../b", "/a/./b", "/a//b", "/a/", "/a\x00b", "/a\nb", "\x1b[31m", "/é", "",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := parsePath(nil, s)
		if err != nil {
			if !errors.Is(err, errBadPath) {
				t.Fatalf("parsePath(nil, %q) refused with %v, not a bad path", s, err)
			}
			return
		}
		if v.text != s || v.kind != kindPath || !slotTakes(v) {
			t.Fatalf("parsePath(nil, %q) = %+v", s, v)
		}
		if !filepath.IsAbs(s) || filepath.Clean(s) != s || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
			t.Fatalf("the path %q passed and is not absolute, clean, UTF-8 and free of control characters", s)
		}
		if again, err := parsePath(nil, v.text); err != nil || again.text != v.text {
			t.Fatalf("the path %q passed once and not again: %v", s, err)
		}
	})
}

// FuzzParseTag (tests.generated.1): whatever name a caller hands as a tag,
// the check does not panic, and a name it passes is a rev parseRev passes
// that names one tag: not HEAD, not @, and no ref of another kind.
func FuzzParseTag(f *testing.F) {
	for _, seed := range []string{"v1", "v1.2.0", "release/v1", "HEAD", "@", "refs/heads/main", "refs/tags/v1", "-n", "v1..v2", "v1^{}", seedCommit} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := parseTag(s)
		if err != nil {
			return
		}
		if v.text != s || v.kind != kindTag || !slotTakes(v) {
			t.Fatalf("parseTag(%q) = %+v", s, v)
		}
		if _, err := parseRev(s); err != nil {
			t.Fatalf("the tag %q passed, and parseRev refuses it: %v", s, err)
		}
		if s == "HEAD" || s == "@" || strings.HasPrefix(s, "refs/") {
			t.Fatalf("the tag %q passed and names no tag", s)
		}
	})
}

// TestARefusedSourceIsQuotedOnlyWhenItMayBeShown: a source with a password in
// it is refused with the part that holds it named and what to write instead,
// and no part of the value, by every read that takes a source; one with none
// is quoted. Planted failure: the source quoted in parseURL or parseSource.
func TestARefusedSourceIsQuotedOnlyWhenItMayBeShown(t *testing.T) {
	t.Parallel()
	g := &Git{}
	reads := map[string]func(from string) error{
		"versions": func(from string) error { _, _, err := g.Versions(t.Context(), from); return err },
		"fetch":    func(from string) error { _, err := g.fetch(t.Context(), from, "v1.0.0"); return err },
		"fetched":  func(from string) error { _, err := g.fetched(t.Context(), from, "v1.0.0"); return err },
		"tag info": func(from string) error { _, err := g.tagInfo(t.Context(), from, "v1.0.0"); return err },
		"tip":      func(from string) error { _, err := g.TipFile(t.Context(), from, "rulebook.yaml"); return err },
	}
	for name, read := range reads {
		for _, from := range []string{
			"https://someone:kumquat@host.example/r", "https://someone:kum/quat@host.example/r", "ssh://someone:kum/quat@host.example/r",
			"https://host.example/r?token=kumquat", "host.example/r?token=kum:quat", "host.example/r?token=kumquat&next=https://x.example",
			"someone:kumquat@host.example/r", "someone:kum/quat@host.example/r", "http://someone:kumquat@host.example/r",
		} {
			err := read(from)
			if err == nil {
				t.Errorf("%s: a source with a password in it was taken", name)
				continue
			}
			if said := err.Error(); strings.Contains(said, "kum") || strings.Contains(said, "quat") || strings.Contains(said, "someone") || !strings.Contains(said, "so it is not shown; "+model.SourceMend) {
				t.Errorf("%s: %s; want the part named, nothing of the value, and the mend", name, said)
			}
		}
		for _, from := range []string{"https://host.example", "host.example/r"} {
			if err := read(from); err == nil || !strings.Contains(err.Error(), strconv.Quote(from)) {
				t.Errorf("%s: %v; want %q quoted", name, err, from)
			}
		}
	}
}

// FuzzParseSource (tests.generated.1): whatever a caller hands as where a
// release is fetched from, the check does not panic. A source it passes
// is a path parsePath passes in this system's form, written with a slash and
// never begun with two, with no transport helper's ::, or a host URL that parseURL passes as
// it is; a host source it refuses is refused as no host URL, never as a path.
func FuzzParseSource(f *testing.F) {
	for _, seed := range []string{"/repo/mirror.git", "//host/share/r.git", "https://example.org/r.git", "ssh://host/r.git", "ssh://git@host:22/r.git", "https://u@h/r", "ext::sh -c x", "/a::b", "host:path", "relative", "file:///repo/r.git", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := parseSource(nil, s)
		if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "ssh://") {
			if err != nil {
				if !errors.Is(err, errBadURL) {
					t.Fatalf("parseSource(nil, %q): %v, want refused as no host URL", s, err)
				}
				return
			}
			if v.kind != kindURL || v.text != s || !slotTakes(v) {
				t.Fatalf("the host source %q passed as %+v", s, v)
			}
			return
		}
		if err != nil {
			return
		}
		if p, perr := parsePath(nil, filepath.FromSlash(s)); perr != nil || p.text != v.text || strings.Contains(s, "::") || !strings.Contains(s, "/") || strings.HasPrefix(s, "//") {
			t.Fatalf("the source %q passed as %+v, and is no clean path or holds ::", s, v)
		}
	})
}

// slotTakes is whether the slot kind a value of v's kind fills in a verb
// (verbs.go) takes v as it is: every value a parse function passes is
// checked again there, by gitrun.
func slotTakes(v value) bool {
	k, ok := map[valueKind]gitrun.Kind{
		kindRev:  slotCommitOf(),
		kindPath: gitrun.Path(),
		kindTag:  slotTagSpec(),
		kindURL:  slotURL(),
	}[v.kind]
	if !ok {
		return false
	}
	_, err := k.Value(v.text)
	return err == nil
}

// TestASourceInSlashFormIsTheFolderThisSystemNames: a pin writes a path in
// slash form, and the source it names is the folder this system names by
// it, so the slash form of an absolute folder passes as that folder, and
// the same form with a step that climbs, or cut at its first slash and
// rooted by a doubled one, as a share or a device is written, is refused.
// Planted failure: parseSource judging the slash form as it is, red where
// the system's separator is not the slash.
func TestASourceInSlashFormIsTheFolderThisSystemNames(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "book.git")
	slash := filepath.ToSlash(dir)
	if v, err := parseSource(nil, slash); err != nil || v.kind != kindPath || v.text != dir {
		t.Errorf("parseSource(nil, %q) = %+v, %v, want the path %q", slash, v, err, dir)
	}
	_, rest, _ := strings.Cut(slash, "/")
	for _, s := range []string{slash + "/../book.git", "//" + rest} {
		if v, err := parseSource(nil, s); err == nil {
			t.Errorf("the source %q passed as %+v", s, v)
		}
	}
}
