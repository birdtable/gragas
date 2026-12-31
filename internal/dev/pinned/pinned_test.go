package pinned_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// pinText is a pin of release 1.0.0.
const pinText = `{"format":1,"rulebooks":[{"name":"book","source":"https://example.com/book.git","version":"1.0.0"}],"tags":["part:go"]}` + "\n"

// writePin writes the pin at root and, beside it, the fingerprint file holding
// line, or none when line is "".
func writePin(t *testing.T, root, line string) {
	t.Helper()
	write(t, filepath.Join(root, filepath.FromSlash(pinned.PinFile)), pinText)
	if line != "" {
		write(t, filepath.Join(root, filepath.FromSlash(pinned.FingerprintFile)), line)
	}
}

// world is a repository at a folder of the test's own whose releases folder holds one
// release, and the content hash that release sums to.
func world(t *testing.T) (root, dir, sum string) {
	t.Helper()
	root = testenv.TempDir(t)
	dir = filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef", "c0ffee")
	write(t, filepath.Join(dir, "rulebook", "rulebook.yaml"), "name: book\nversion: 1.0.0\n")
	write(t, filepath.Join(dir, "presets", "a", "a.yml"), "a: 1\n")
	// the source's bare repository beside the releases is no release
	write(t, filepath.Join(root, filepath.FromSlash(pinned.Releases), "0123456789abcdef.git", "HEAD"), "ref: x\n")
	sum, err := treepin.Tree(dir, 100, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return root, dir, sum
}

// inClone is the clone's own releases folder at root, which a test that places a release of its
// own reads by BookIn, so a ReleasesVar the run was given never sends it elsewhere.
func inClone(root string) string { return filepath.Join(root, filepath.FromSlash(pinned.Releases)) }

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestBookIsTheReleaseAtThePinsHash: the folder whose tree sums to the line of
// pinned.FingerprintFile is the book; a pin with no release there or at another hash is an
// error naming the line that places it, and a fingerprint file that is missing, empty, of
// two lines or of no t2 digest is an error naming the file. Risk: a test reading a release
// nothing holds it to, or skipping when none is placed.
func TestBookIsTheReleaseAtThePinsHash(t *testing.T) {
	t.Parallel()
	root, dir, sum := world(t)
	writePin(t, root, sum+"\n")
	rel, err := pinned.BookIn(root, inClone(root))
	if err != nil || rel.Dir != dir || rel.Hash != sum || rel.Releases != inClone(root) {
		t.Fatalf("BookIn = %+v, %v; want %s at %s, found in %s", rel, err, dir, sum, inClone(root))
	}
	zeros := "t2:" + strings.Repeat("0", 64)
	for _, c := range []struct{ name, line, want string }{
		{"another hash", zeros + "\n", pinned.FetchLine},
		{"no file", "", pinned.FingerprintFile},
		{"an empty file", "\n", pinned.FingerprintFile},
		{"two lines", zeros + "\n" + zeros + "\n", pinned.FingerprintFile},
		{"no t2 digest", "sha256:" + strings.Repeat("0", 64) + "\n", pinned.FingerprintFile},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _, _ := world(t)
			writePin(t, root, c.line)
			if _, err := pinned.BookIn(root, inClone(root)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("BookIn = %v; want an error naming %q", err, c.want)
			}
		})
	}
	t.Run("none placed", func(t *testing.T) {
		t.Parallel()
		root := testenv.TempDir(t)
		writePin(t, root, sum+"\n")
		if _, err := pinned.BookIn(root, inClone(root)); err == nil || !strings.Contains(err.Error(), pinned.FetchLine) {
			t.Errorf("BookIn with no releases folder = %v; want an error naming %q", err, pinned.FetchLine)
		}
	})
}

// TestBookIsOfThePinsVersion: a release that sums to the fingerprint file's line and states
// another version than the pin, or none, is refused with the pin and the fingerprint file named,
// whether it is its source files or a package. Risk: the pin's version raised alone, and the
// gate green on the release before it.
func TestBookIsOfThePinsVersion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, text, says string }{
		"the source files of another version": {"rulebook/rulebook.yaml", "name: book\nversion: 0.9.0\n", "release 0.9.0"},
		"the source files of no version":      {"rulebook/rulebook.yaml", "name: book\n", "no version"},
		"a package of another version":        {"rulebook.json", `{"name":"book","version":"0.9.0"}` + "\n", "release 0.9.0"},
		"a package of no version":             {"rulebook.json", "{}\n", "no version"},
		"a package that does not read":        {"rulebook.json", "{\n", "rulebook.json"},
		"the source files of the version":     {"rulebook/rulebook.yaml", "name: book\nversion: 1.0.0\n", ""},
		"a version in quotes":                 {"rulebook/rulebook.yaml", "name: book\nversion: \"1.0.0\" # the first\n", ""},
		"a version of something else":         {"rulebook/rulebook.yaml", "name: book\nimports:\n  - version: 1.0.0\n", "no version"},
		"a package of the version":            {"rulebook.json", `{"name":"book","version":"1.0.0"}` + "\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, dir, _ := world(t)
			write(t, filepath.Join(dir, filepath.FromSlash(c.file)), c.text)
			sum, err := treepin.Tree(dir, 100, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			writePin(t, root, sum+"\n")
			rel, err := pinned.BookIn(root, inClone(root))
			if c.says == "" {
				if err != nil || rel.Dir != dir {
					t.Errorf("BookIn = %+v, %v; want %s", rel, err, dir)
				}
				return
			}
			if err == nil {
				t.Fatalf("BookIn = %+v; want it refused, saying %q", rel, c.says)
			}
			for _, want := range []string{c.says, pinned.PinFile, pinned.FingerprintFile} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("BookIn = %v; want an error naming %q", err, want)
				}
			}
		})
	}
}

// TestABookLookupChangesNothing: Book reads the releases folder and writes nothing in it, so
// the tests that read the book in parallel never race a write. Risk: a lookup that places,
// marks or tidies a release.
func TestABookLookupChangesNothing(t *testing.T) {
	t.Parallel()
	root, _, sum := world(t)
	writePin(t, root, sum+"\n")
	before := snapshot(t, root)
	if _, err := pinned.BookIn(root, inClone(root)); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, root); !maps.Equal(before, after) {
		t.Errorf("the lookup changed the repository: %v, then %v", before, after)
	}
}

// snapshot is every path below root with its mode, size and time of change.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Each path's own record, never the walk's entry: on Windows the entry is the parent's
		// index, which NTFS brings up to date lazily, so a read that opens a folder can move it.
		info, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("stat %s: %w", p, err)
		}
		out[p] = fmt.Sprint(info.Mode(), info.ModTime(), info.Size())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTheReleasesVarNamesAnAbsoluteCleanFolderOrIsRefused: unset, the releases folder is the
// clone's own; set, it is the folder the variable names, a / read as the separator; a value that is
// relative or not clean is refused, naming the variable, and never joined to the clone. Risk: a
// folder named by halves, so the fetch and the reads go to a folder nobody named, or one below the
// clone a relative value lands in.
func TestTheReleasesVarNamesAnAbsoluteCleanFolderOrIsRefused(t *testing.T) {
	t.Parallel()
	root, abs := testenv.TempDir(t), testenv.TempDir(t)
	slash := filepath.ToSlash(abs)
	for _, c := range []struct{ name, set, want string }{
		{"unset", "", inClone(root)},
		{"an absolute, clean folder", abs, abs},
		{"a / as the separator", filepath.ToSlash(abs) + "/releases", filepath.Join(abs, "releases")},
	} {
		if got, err := pinned.Folder(root, releasesEnv(c.set)); err != nil || got != c.want {
			t.Errorf("%s: Folder = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, c := range []struct{ name, set string }{
		{"relative", "releases"},
		{"relative below the clone", filepath.Join(".tools", "releases")},
		{"a .. in it", slash + "/../releases"},
		{"a . in it", slash + "/./releases"},
		{"a separator at its end", slash + "/"},
	} {
		got, err := pinned.Folder(root, releasesEnv(c.set))
		if err == nil || got != "" || !strings.Contains(err.Error(), pinned.ReleasesVar) || !strings.Contains(err.Error(), "absolute, clean") {
			t.Errorf("%s (%q): Folder = %q, %v; want a refusal naming %s", c.name, c.set, got, err, pinned.ReleasesVar)
		}
	}
}

// TestARefusalSaysTheVariableNamedTheFolder: a refusal of the clone's own releases folder says
// nothing more, and one of a folder ReleasesVar names says that folder and the variable. Risk: a
// folder the trust walk refuses read as the clone's, so the person never learns the variable sent
// the fetch there.
func TestARefusalSaysTheVariableNamedTheFolder(t *testing.T) {
	t.Parallel()
	root, abs := testenv.TempDir(t), testenv.TempDir(t)
	if got := pinned.Named(root, inClone(root)); got != "" {
		t.Errorf("Named of the clone's own folder = %q, want none", got)
	}
	if got := pinned.Named(root, abs); !strings.Contains(got, abs) || !strings.Contains(got, pinned.ReleasesVar) {
		t.Errorf("Named of %s = %q, want it and %s", abs, got, pinned.ReleasesVar)
	}
}

// releasesEnv is an environment that sets pinned.ReleasesVar to set, after an
// entry that names another folder, so the last entry is the one read; "" is
// one that holds none, only a variable whose name begins with it.
func releasesEnv(set string) []string {
	if set == "" {
		return []string{pinned.ReleasesVar + "_NOT=/elsewhere"}
	}
	return []string{pinned.ReleasesVar + "=/elsewhere", pinned.ReleasesVar + "=" + set}
}

// TestTheTestsKeepTheReleasesVar: the variable every test package keeps from its run is the one
// Folder reads. Risk: a run that fetched the release into the folder it named, and tests that read
// the clone's empty one, red with no word of the variable.
func TestTheTestsKeepTheReleasesVar(t *testing.T) {
	t.Parallel()
	if configtest.ReleasesVar != pinned.ReleasesVar {
		t.Errorf("the tests keep %q, and Folder reads %q", configtest.ReleasesVar, pinned.ReleasesVar)
	}
}

// TestStatedIsThePackagesRulesOrNothing: a release with no rulebook.json states nothing and is no
// error, one that is a package states every rule of its rule files, and one whose rule line cannot
// be read, or whose rulebook.json is a folder, is an error, never read as a release of files. Risk: a
// damaged package read from files it does not hold, or a rule left out without a word.
func TestStatedIsThePackagesRulesOrNothing(t *testing.T) {
	t.Parallel()
	_, dir, _ := world(t)
	rel := pinned.Release{Dir: dir}
	if rules, held, err := rel.Stated(); rules != nil || held || err != nil {
		t.Errorf("Stated with no rulebook.json = %v, %v, %v; want nothing", rules, held, err)
	}
	write(t, filepath.Join(dir, "rulebook.json"), "{}\n")
	file := filepath.Join(dir, "code", "go", "rules", "errors.jsonl")
	const line = `{"id":"go.errors.1","statement":"Wrap an error.","strength":"must","status":"active",` +
		`"origin":"migrated","files":["repository","**/*.go"],"tags":["code"],"reasoning":{"definition":"d","pros":["p"],"cons":["c"]}}` + "\n"
	write(t, file, line)
	want := []pinned.Rule{{
		ID: "go.errors.1", Status: "active", Strength: "must", Statement: "Wrap an error.", Definition: "d",
		Pros: []string{"p"}, Cons: []string{"c"}, Paths: []string{"**/*.go"},
	}}
	if rules, held, err := rel.Stated(); !held || err != nil || !reflect.DeepEqual(rules, want) {
		t.Errorf("Stated = %v, %v, %v; want %v", rules, held, err, want)
	}
	for bad, said := range map[string]string{
		"{":       "it is no rule",
		`{"a":1}`: "no id",
		line:      "in a line before it",
		`{"id":"go.errors.2","status":"live","strength":"must"}`:                                 "the status",
		`{"id":"go.errors.2","status":"active","strength":"may be"}`:                             "the strength",
		`{"id":"go.errors.2","status":"active","strength":"must","scope":{"paths":["**/*.go"]}}`: "holds scope",
	} {
		write(t, file, line+bad)
		if _, _, err := rel.Stated(); err == nil || !strings.Contains(err.Error(), said) || !strings.Contains(err.Error(), "errors.jsonl:2") {
			t.Errorf("Stated over the line %q = %v; want an error saying %q of line 2", bad, err, said)
		}
	}
	_, folder, _ := world(t)
	write(t, filepath.Join(folder, "rulebook.json", "a"), "a")
	if _, _, err := (pinned.Release{Dir: folder}).Stated(); err == nil || !strings.Contains(err.Error(), "no plain file") {
		t.Errorf("Stated over a folder = %v; want the refusal", err)
	}
}
