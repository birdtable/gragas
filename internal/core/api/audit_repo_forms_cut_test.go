package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/audit"
)

// formsFound is the kinds the shipped forms count in text, sorted.
func formsFound(t *testing.T) func(p, text string) []string {
	t.Helper()
	var counting []audit.Counting
	for _, c := range shippedCounting(t) {
		counting = append(counting, audit.Counting{Forms: c.Forms})
	}
	return func(p, text string) []string {
		found, err := audit.CountForms(counting, p, strings.NewReader(text))
		if err != nil {
			t.Error(err)
		}
		var got []string
		for _, c := range found {
			got = append(got, c.Kind)
		}
		slices.Sort(got)
		return got
	}
}

// piece is what a long line is cut into.
const piece = 64 << 10

// TestTheCutMovesOverEveryPlaceOfAComment: wherever a long line is cut inside
// a shipped comment, with the comment's blank short or 300 long, the comment
// is counted once. Planted failures: an opening kept as text, so a long blank
// drops it, and a half word that drops its opening.
func TestTheCutMovesOverEveryPlaceOfAComment(t *testing.T) {
	t.Parallel()
	found := formsFound(t)
	for _, c := range []struct {
		file, before, leader, rest string
	}{
		{"a.js", ".", "/*", "eslint-disable */"},
		{"a.js", ".", "/*", "eslint no-console: off */"},
		{"a.js", ".", "//", "eslint-disable-next-line"},
		{"a.vue", ".", "<!--", "eslint-disable-->"},
		{"a.ts", ".", "//", "@ts-ignore"},
		{"a.ts", ".", "/*", "@ts-expect-error */"},
		{"a.ts", " ", "//", "@ts-nocheck"},
		{"a.json", ".", "//", "gitleaks:" + "allow"},
		{"a.ts", ".", "//", "ast-grep-" + "ignore"},
		{"a.html", ".", "<!--", "ast-grep-" + "ignore -->"},
		{"a.yml", ".", "#", "ast-grep-" + "ignore"},
	} {
		for _, gap := range []string{" ", strings.Repeat(" ", 300)} {
			comment := c.leader + gap + c.rest
			for at := range len(comment) + 1 {
				before := strings.Repeat(c.before, piece-at-1) + " "
				if got := found(c.file, before+comment); len(got) != 1 {
					t.Errorf("%s %q with a gap of %d, cut at %d: %v, want one", c.file, c.leader+c.rest, len(gap), at, got)
					break
				}
			}
		}
	}
}

// TestNoBlankOrCutHidesAComment: a comment stays counted however long the
// blank in it, whatever blank JavaScript skips stands there, and after a first
// comment longer than one piece.
func TestNoBlankOrCutHidesAComment(t *testing.T) {
	t.Parallel()
	found := formsFound(t)
	long := strings.Repeat(" ", 70_000)
	for _, tc := range []struct{ name, file, text string }{
		{"a line comment's long blank", "a.ts", "//" + long + "@ts-ignore\n"},
		{"a block's long blank, the cut in the word", "a.js", strings.Repeat(".", piece-606) + "/*" + strings.Repeat(" ", 600) + "eslint-disable */"},
		{"a block's last line, long blank", "a.ts", "/*\n" + long + "@ts-ignore */\n"},
		{"ts-nocheck after a long line comment", "a.ts", "// " + strings.Repeat("a", 70_000) + "\n// @ts-nocheck\n"},
		{"ts-nocheck after a no-break space", "a.ts", "\u00a0// @ts-nocheck\n"},
		{"ts-nocheck after a line separator", "a.ts", "\u2028// @ts-nocheck\n"},
		{"a vertical tab before ts-ignore", "a.ts", "//\v@ts-ignore\n"},
		{"a vertical tab before eslint-disable", "a.js", "/*\veslint-disable */\n"},
		{"a vertical tab after eslint-disable", "a.js", "/* eslint-disable\v*/\n"},
		{"a block's last line after a lone carriage return", "a.ts", "/*\r@ts-ignore */\n"},
	} {
		if got := found(tc.file, tc.text); len(got) != 1 {
			t.Errorf("%s: %v, want one", tc.name, got)
		}
	}
}

// TestAVeryLargeFileIsCountedInTime: 16 MiB of openings and half words on one
// line is counted well inside a generous limit, so that no file holds a run.
func TestAVeryLargeFileIsCountedInTime(t *testing.T) {
	t.Parallel()
	found := formsFound(t)
	for p, part := range map[string]string{"a.ts": "/* @ts-ignor // ", "a.js": "/* eslint-disabl <!-- "} {
		text := strings.Repeat(part, (16<<20)/len(part))
		done := make(chan struct{})
		go func() {
			defer close(done)
			found(p, text)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Minute):
			t.Fatalf("%s: %d MiB is not counted after two minutes", p, len(text)>>20)
		}
	}
}
