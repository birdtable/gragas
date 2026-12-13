package release

import (
	"strings"
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const newestFolder = "/versions"

const newestWithdrawn = "format: 1\nwithdrawn:\n  - release: 1.2.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"

// TestNewestIsTheHighestVersionTheWithdrawnListDoesNotName: the versions of a
// folder source are compared by number, not as text, and a version the list
// names is not chosen, so a withdrawn newest falls back to the one before it.
// Planted failure: a text sort (1.9.0 above 1.10.0), or the list not read.
func TestNewestIsTheHighestVersionTheWithdrawnListDoesNotName(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		versions []string
		list     string
		want     string
	}{
		"by number":         {[]string{"1.9.0", "1.10.0", "1.2.0"}, "", "1.10.0"},
		"skips a withdrawn": {[]string{"1.0.0", "1.1.0", "1.2.0"}, newestWithdrawn, "1.1.0"},
		"all withdrawn":     {[]string{"1.2.0"}, newestWithdrawn, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			for _, v := range c.versions {
				w.SeedFolderRelease(newestFolder, "v"+v, map[string]string{"rules.yaml": "r: 1\n"})
			}
			list := c.list
			if list == "" {
				list = "format: 1\nwithdrawn: []\n"
			}
			w.CommitTip(newestFolder, "withdrawn.yaml", list)
			got, _, err := Newest(t.Context(), w.Ports().Medium, newestFolder)
			if err != nil || got != c.want {
				t.Fatalf("Newest = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// TestNewestOfAGitSourceIsItsHighestVersionTag: the tags of a git source are
// its versions, so Newest answers the highest by number and notes a tag that
// names none.
// Planted failure: a git source refused as before, a text sort (1.9.0 above
// 1.10.0), or a tag that names no version chosen or left out with no note.
func TestNewestOfAGitSourceIsItsHighestVersionTag(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	for _, tag := range []string{"v1.9.0", "v1.10.0", "light"} {
		w.SeedRelease("example.com/book", tag, map[string]string{"rules.yaml": "r: 1\n"})
	}
	w.CommitTip("example.com/book", "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
	got, notes, err := Newest(t.Context(), w.Ports().Medium, "example.com/book")
	if err != nil || got != "1.10.0" || len(notes) != 1 || !strings.Contains(notes[0], "light") {
		t.Fatalf("Newest of a git source = %q, %q, %v; want 1.10.0, with a note for light", got, notes, err)
	}
}

// TestNewestOfAGitSourceAtAURLIsItsHighestVersionTag: a git source at a URL
// is listed as one at a path is, so Newest answers its highest version tag,
// and one whose tags name no version has none.
// Planted failure: a URL refused before it is listed, or answered with no
// version and no error.
func TestNewestOfAGitSourceAtAURLIsItsHighestVersionTag(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	const url = "https://example.com/book.git"
	for _, tag := range []string{"v1.2.0", "v1.10.0"} {
		w.SeedRelease(url, tag, map[string]string{"rules.yaml": "r: 1\n"})
	}
	w.CommitTip(url, "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
	if got, _, err := Newest(t.Context(), w.Ports().Medium, url); err != nil || got != "1.10.0" {
		t.Fatalf("Newest of a git source at a URL = %q, %v; want 1.10.0", got, err)
	}
	// the control: a URL whose one tag names no version has none
	const none = "https://example.com/none.git"
	w.SeedRelease(none, "light", map[string]string{"rules.yaml": "r: 1\n"})
	w.CommitTip(none, "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
	if got, notes, err := Newest(t.Context(), w.Ports().Medium, none); err != nil || got != "" || len(notes) != 1 {
		t.Fatalf("Newest of a URL with no version tag = %q, %q, %v; want none, with a note for light", got, notes, err)
	}
}
