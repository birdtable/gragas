package release_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

const (
	sumA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	sumB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

const head = "gragas-digests 1\nformat 3\ncontract 1.4\n"

// TestADigestListInItsFormatIsReadAndWrittenBack: a list in the format
// docs/architecture.md writes down is read to its lines, and MarshalList
// writes the same bytes back. Planted failure: a line dropped or reordered
// on the way in or out.
func TestADigestListInItsFormatIsReadAndWrittenBack(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"no files":                     head,
		"two files":                    head + sumA + "  a/b.yaml\n" + sumB + "  rulebook.yaml\n",
		"a space inside":               head + sumA + "  docs/a b.md\n",
		"a dotted name":                head + sumA + "  .github/x.yaml\n" + sumA + "  .gitignore\n",
		"an older format and contract": "gragas-digests 1\nformat 2\ncontract 0.9\n" + sumA + "  x\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, err := release.ParseList([]byte(data))
			if err != nil {
				t.Fatalf("ParseList = %v; want it read", err)
			}
			if back := string(release.MarshalList(l)); back != data {
				t.Errorf("MarshalList(ParseList(x)) = %q; want %q", back, data)
			}
		})
	}
	l, _ := release.ParseList([]byte(head + sumA + "  a/b.yaml\n"))
	if l.Format != 3 || l.Contract != "1.4" || len(l.Files) != 1 || l.Files[0] != (release.Entry{Path: "a/b.yaml", Digest: sumA}) {
		t.Errorf("ParseList = %+v; want format 3, contract 1.4 and the one file", l)
	}
}

// TestADigestListOutOfItsFormatIsRefusedWithItsLine: every way a list can
// break its format is refused as malformed, naming the line or the path:
// an unknown line, a path named twice, a path out of order, and a path
// that leaves the tag among them. Planted failure: any one case of
// ParseList or pathFault taken out.
func TestADigestListOutOfItsFormatIsRefusedWithItsLine(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ data, want string }{
		"empty":                     {"", "is empty"},
		"no last line break":        {strings.TrimSuffix(head, "\n"), "line break"},
		"not UTF-8":                 {head + sumA + "  a\xff\n", "UTF-8"},
		"another first line":        {"gragas-digest 1\nformat 3\ncontract 1.4\n", ":1:"},
		"a first line of version 0": {"gragas-digests 0\nformat 3\ncontract 1.4\n", ":1:"},
		"a first line with a zero":  {"gragas-digests 01\nformat 3\ncontract 1.4\n", ":1:"},
		"no format line":            {"gragas-digests 1\n", "ends before"},
		"a format of 0":             {"gragas-digests 1\nformat 0\ncontract 1.4\n", ":2:"},
		"a format signed":           {"gragas-digests 1\nformat +3\ncontract 1.4\n", ":2:"},
		"a contract of one number":  {"gragas-digests 1\nformat 3\ncontract 1\n", ":3:"},
		"a contract of three":       {"gragas-digests 1\nformat 3\ncontract 1.4.0\n", ":3:"},
		"an unknown line":           {head + "signer example\n", ":4:"},
		"a blank line":              {head + sumA + "  a\n\n", ":5:"},
		"a carriage return":         {head + sumA + "  a\r\n", "control character"},
		"one space":                 {head + sumA + " a\n", ":4:"},
		"an uppercase digest":       {head + strings.Repeat("A", 64) + "  a\n", ":4:"},
		"a short digest":            {head + sumA[1:] + "  a\n", ":4:"},
		"a path named twice":        {head + sumA + "  a\n" + sumB + "  a\n", "named twice"},
		"a path out of order":       {head + sumA + "  b\n" + sumA + "  a\n", "out of byte order"},
		"uppercase sorts first":     {head + sumA + "  a\n" + sumA + "  B\n", "out of byte order"},
		"an empty path":             {head + sumA + "  \n", "is empty"},
		"an absolute path":          {head + sumA + "  /etc/passwd\n", "leaves the tag"},
		"a climbing path":           {head + sumA + "  ../outside\n", "leaves the tag"},
		"a climb inside":            {head + sumA + "  a/../../outside\n", "leaves the tag"},
		"a climb at the end":        {head + sumA + "  a/..\n", "leaves the tag"},
		"a backslash":               {head + sumA + "  a\\..\\b\n", "backslash"},
		"a drive":                   {head + sumA + "  C:x\n", "colon"},
		"a dot":                     {head + sumA + "  .\n", "not clean"},
		"a doubled slash":           {head + sumA + "  a//b\n", "not clean"},
		"a dot part":                {head + sumA + "  a/./b\n", "not clean"},
		"a trailing slash":          {head + sumA + "  a/\n", "not clean"},
		"a dot first":               {head + sumA + "  ./a\n", "not clean"},
		"a dot at the end":          {head + sumA + "  a/.\n", "not clean"},
		"a tab":                     {head + sumA + "  a\tb\n", "control character"},
		"a space at the end":        {head + sumA + "  a \n", "space"},
		"a space at a part's start": {head + sumA + "  a/ b\n", "space"},
		"three spaces":              {head + sumA + "   a\n", "space"},
		".git":                      {head + sumA + "  .git\n", ".git"},
		"inside .git":               {head + sumA + "  .git/config\n", ".git"},
		"the list itself":           {head + sumA + "  " + release.ListPath + "\n", "digest list itself"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := release.ParseList([]byte(c.data))
			r, ok := errors.AsType[*release.Refused](err)
			if !ok || r.Cause != release.ListMalformed {
				t.Fatalf("ParseList(%q) = %v; want it refused as %s", c.data, err, release.ListMalformed)
			}
			if !strings.Contains(r.Msg, c.want) {
				t.Errorf("%q; want it to say %q", r.Msg, c.want)
			}
		})
	}
}

// TestADigestListPastItsBoundsIsRefused: a list over its byte bound or its
// count of files is refused before its lines are read. Planted failure:
// either bound taken out.
func TestADigestListPastItsBoundsIsRefused(t *testing.T) {
	t.Parallel()
	big := make([]byte, release.MaxList+1)
	if _, err := release.ParseList(big); !strings.Contains(errString(err), "over the") {
		t.Errorf("ParseList of %d bytes = %v; want it refused over the bound", len(big), err)
	}
	var b strings.Builder
	b.WriteString(head)
	for i := range release.MaxEntries + 1 {
		fmt.Fprintf(&b, "%s  f%06d\n", sumA, i)
	}
	if _, err := release.ParseList([]byte(b.String())); !strings.Contains(errString(err), "names 20001 files") {
		t.Errorf("ParseList of %d files = %v; want it refused over the count", release.MaxEntries+1, err)
	}
}

// TestADigestListOfANewerVersionIsNotReady: a first line naming a newer
// version of the list is not ready, naming both. Planted failure: a newer
// list refused as malformed, or read.
func TestADigestListOfANewerVersionIsNotReady(t *testing.T) {
	t.Parallel()
	_, err := release.ParseList([]byte("gragas-digests 2\nanything at all\n"))
	notReadyAs(t, err, "digest list", "2", "1")
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
