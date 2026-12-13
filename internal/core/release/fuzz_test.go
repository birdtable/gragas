package release_test

import (
	"errors"
	"regexp"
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
