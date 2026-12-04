package release_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// readable is whether err is one of the two answers a parser of a fetched
// file may give: refused or not ready. Anything else, a panic above all,
// is a fault of the parser.
func readable(err error) bool {
	if _, ok := errors.AsType[*release.Refused](err); ok {
		return true
	}
	_, ok := errors.AsType[*release.NotReady](err)
	return ok
}

// FuzzParseList holds ParseList to its format on any bytes: it refuses or
// is not ready, or what it read MarshalList writes back byte for byte, so
// no line was dropped, reordered or read loosely, and every path it read
// stays in the tag.
func FuzzParseList(f *testing.F) {
	for _, s := range []string{
		head,
		head + sumA + "  a/b.yaml\n" + sumB + "  rulebook.yaml\n",
		head + sumA + "  ../outside\n",
		head + sumA + "  b\n" + sumA + "  a\n",
		"gragas-digests 2\n",
		"",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		l, err := release.ParseList(data)
		if err != nil {
			if !readable(err) {
				t.Fatalf("ParseList(%q) = %v; want refused or not ready", data, err)
			}
			return
		}
		if back := release.MarshalList(l); !bytes.Equal(back, data) {
			t.Fatalf("MarshalList(ParseList(%q)) = %q; want the bytes read", data, back)
		}
		for i, e := range l.Files {
			if strings.HasPrefix(e.Path, "/") || e.Path == ".." || strings.HasPrefix(e.Path, "../") || strings.Contains(e.Path, "/../") || strings.ContainsAny(e.Path, "\\:\r\n") {
				t.Fatalf("ParseList read the path %q, which leaves the tag", e.Path)
			}
			if i > 0 && l.Files[i-1].Path >= e.Path {
				t.Fatalf("ParseList read %q after %q, out of strict order", e.Path, l.Files[i-1].Path)
			}
		}
	})
}

var (
	releaseForm = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	dateForm    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// FuzzParseWithdrawn holds ParseWithdrawn to its format on any bytes: it
// refuses or is not ready, or every entry it read names a release once,
// with a reason and a date, and an archive it read names its successor
// and date.
func FuzzParseWithdrawn(f *testing.F) {
	for _, s := range []string{
		"format: 1\nwithdrawn:\n  - release: 1.2.2\n    reason: a fault\n    date: 2026-11-01\narchived:\n  successor: example.com/next\n  date: 2026-12-02\n",
		"format: 1\nwithdrawn: []\n",
		"format: 2\n",
		"format: 1\nwithdrawn:\n  - &a\n    release: 1.2.2\n  - *a\n",
		"- 1\n",
		"",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		w, err := release.ParseWithdrawn(data)
		if err != nil {
			if !readable(err) {
				t.Fatalf("ParseWithdrawn(%q) = %v; want refused or not ready", data, err)
			}
			return
		}
		seen := map[string]bool{}
		for _, e := range w.Entries {
			if !releaseForm.MatchString(e.Release) || e.Reason == "" || !dateForm.MatchString(e.Date) || seen[e.Release] {
				t.Fatalf("ParseWithdrawn(%q) read %+v; want a release named once, a reason and a date", data, e)
			}
			seen[e.Release] = true
		}
		if a := w.Archived; a != nil && (a.Successor == "" || !dateForm.MatchString(a.Date)) {
			t.Fatalf("ParseWithdrawn(%q) read the archive %+v; want its successor and date", data, a)
		}
	})
}
