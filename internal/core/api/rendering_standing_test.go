package coreapi

import "testing"

// TestOnlyLineEndsLeaveAPageStandingAsWritten: a text page with CRLF ends
// stands at the digest it was written with; a changed letter, a lone CR and a
// data file with CRLF ends do not.
// Risk: a page changed by hand is taken for the one written and deleted.
func TestOnlyLineEndsLeaveAPageStandingAsWritten(t *testing.T) {
	t.Parallel()
	written := RenderingDigest([]byte("one\ntwo\n"))
	for _, c := range []struct {
		name, data string
		stands     bool
	}{
		{"rules/a.md", "one\r\ntwo\r\n", true},
		{"rules/a.md", "one\r\ntwa\r\n", false},
		{"rules/a.md", "one\rtwo\n", false},
		{"data.bin", "one\r\ntwo\r\n", false},
	} {
		if got := standingDigest(c.name, []byte(c.data), written) == written; got != c.stands {
			t.Errorf("%s %q stands as written: %v, want %v", c.name, c.data, got, c.stands)
		}
	}
}
