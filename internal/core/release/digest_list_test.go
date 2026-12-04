package release_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// sha is the lowercase hex of the sha256 of s, worked out apart from the
// digest package the writer uses.
func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// taggedFiles are a release's files as a rulebook's tag holds them, out of
// order: a checker code artifact's files, the bundle and a rule file.
func taggedFiles() []model.File {
	return []model.File{
		{Path: "release/bundle.json", Data: []byte("{}\n")},
		{Path: "checkers/wrapcheck-plugin/testdata/README.md", Data: []byte("tests\n")},
		{Path: "core/rules.yaml", Data: []byte("rules: []\n")},
		{Path: "checkers/wrapcheck-plugin/checker.yaml", Data: []byte("name: wrapcheck-plugin\n")},
	}
}

// TestADigestListIsWrittenInTheFormatFetchReads: a release's files are
// listed each at the sha256 of its bytes, in byte order of path, under the
// versions given, and what MarshalList writes ParseList reads back as
// written. The same files in another order are the same bytes, and the list
// holds no path but the tag's own.
func TestADigestListIsWrittenInTheFormatFetchReads(t *testing.T) {
	t.Parallel()
	files := taggedFiles()
	l, err := release.DigestList(3, "1.4", files)
	if err != nil {
		t.Fatal(err)
	}
	want := "gragas-digests 1\nformat 3\ncontract 1.4\n" +
		sha("name: wrapcheck-plugin\n") + "  checkers/wrapcheck-plugin/checker.yaml\n" +
		sha("tests\n") + "  checkers/wrapcheck-plugin/testdata/README.md\n" +
		sha("rules: []\n") + "  core/rules.yaml\n" +
		sha("{}\n") + "  release/bundle.json\n"
	data := release.MarshalList(l)
	if string(data) != want {
		t.Fatalf("the list is\n%s\nwant\n%s", data, want)
	}
	back, err := release.ParseList(data)
	if err != nil || !reflect.DeepEqual(back, l) {
		t.Fatalf("ParseList of the list written is %+v, %v; want %+v", back, err, l)
	}
	slices.Reverse(files)
	given := slices.Clone(files)
	again, err := release.DigestList(3, "1.4", files)
	if err != nil || !bytes.Equal(release.MarshalList(again), data) {
		t.Errorf("the same files in another order wrote\n%s, %v\nwant the same bytes\n%s", release.MarshalList(again), err, data)
	}
	if !reflect.DeepEqual(files, given) {
		t.Error("DigestList reordered the caller's files")
	}
}

// TestADigestListRefusesWhatFetchWouldRefuse: each file or version a
// consumer's fetch would refuse is refused by the writer, naming it, and
// nothing is written. Control: the same release without the planted file is
// written.
func TestADigestListRefusesWhatFetchWouldRefuse(t *testing.T) {
	t.Parallel()
	if _, err := release.DigestList(3, "1.4", taggedFiles()); err != nil {
		t.Fatalf("control: the clean release is refused: %v", err)
	}
	for _, c := range []struct {
		name     string
		format   int
		contract string
		plant    model.File
		names    string
	}{
		{"climbs", 3, "1.4", model.File{Path: "../outside"}, "leaves the tag"},
		{"absolute", 3, "1.4", model.File{Path: "/etc/passwd"}, "is absolute"},
		{"not clean", 3, "1.4", model.File{Path: "core/./rules.yaml"}, "is not clean"},
		{"backslash", 3, "1.4", model.File{Path: `core\rules.yaml`}, "backslash"},
		{"control character", 3, "1.4", model.File{Path: "core/a\tb"}, "control character"},
		{"not UTF-8", 3, "1.4", model.File{Path: "core/\xff"}, "is not UTF-8 text"},
		{"space at an end", 3, "1.4", model.File{Path: "core/ rules.yaml"}, "space at an end"},
		{"the list itself", 3, "1.4", model.File{Path: release.ListPath}, "the digest list itself"},
		{".git", 3, "1.4", model.File{Path: ".git/config"}, "names .git"},
		{"two of one path", 3, "1.4", model.File{Path: "core/rules.yaml", Data: []byte("other")}, "core/rules.yaml is two files"},
		{"past the file bound", 3, "1.4", model.File{Path: "big", Data: make([]byte, release.MaxFile+1)}, "over the"},
		{"format", 0, "1.4", model.File{Path: "fine"}, "the format 0"},
		{"contract", 3, "1", model.File{Path: "fine"}, `the contract "1"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l, err := release.DigestList(c.format, c.contract, append(taggedFiles(), c.plant))
			refusedAs(t, err, release.ListMalformed, release.ListPath, c.names)
			if l.Files != nil {
				t.Errorf("a refused list still holds %d files", len(l.Files))
			}
		})
	}
}

// TestTheWriterIsHeldToTheCountOfFilesAListMayName: a release of more files
// than a list may name is refused by the writer, as the reader would refuse
// it. Control: one file fewer is written.
func TestTheWriterIsHeldToTheCountOfFilesAListMayName(t *testing.T) {
	t.Parallel()
	files := make([]model.File, release.MaxEntries)
	for i := range files {
		files[i] = model.File{Path: fmt.Sprintf("f/%06d", i)}
	}
	if _, err := release.DigestList(3, "1.4", files); err != nil {
		t.Fatalf("control: %d files are refused: %v", len(files), err)
	}
	_, err := release.DigestList(3, "1.4", append(files, model.File{Path: "g"}))
	refusedAs(t, err, release.ListMalformed, "over the")
}

// FuzzDigestList holds the writer to the reader on any files: DigestList
// refuses, or ParseList reads what MarshalList writes of it back as written,
// with every file at the digest of its bytes. A release never writes a list
// its consumers refuse.
func FuzzDigestList(f *testing.F) {
	for _, s := range []string{
		"core/rules.yaml\nchecker/x/a.go",
		"b\na",
		"a\na",
		"../x",
		"release/digests.txt",
		"",
	} {
		f.Add(s, []byte("bytes"))
	}
	f.Fuzz(func(t *testing.T, paths string, data []byte) {
		var files []model.File
		for i, p := range strings.Split(paths, "\n") {
			files = append(files, model.File{Path: p, Data: append(slices.Clone(data), byte(i))})
		}
		l, err := release.DigestList(3, "1.4", files)
		if err != nil {
			if !readable(err) {
				t.Fatalf("DigestList(%q) = %v; want refused", paths, err)
			}
			return
		}
		back, err := release.ParseList(release.MarshalList(l))
		if err != nil || !reflect.DeepEqual(back, l) {
			t.Fatalf("ParseList of the list DigestList wrote of %q is %+v, %v; want %+v", paths, back, err, l)
		}
		for _, f := range files {
			i := slices.IndexFunc(l.Files, func(e release.Entry) bool { return e.Path == f.Path })
			if i < 0 || l.Files[i].Digest != sha(string(f.Data)) {
				t.Fatalf("%q is not listed at the sha256 of its bytes in %+v", f.Path, l.Files)
			}
		}
	})
}
