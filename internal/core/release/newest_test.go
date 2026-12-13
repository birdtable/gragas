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

// TestNewestOfAGitSourceAsksForTheVersion: a git source lists no versions, so
// Newest answers the medium's refusal, which names the version to give.
func TestNewestOfAGitSourceAsksForTheVersion(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedRelease("example.com/book", "v1.0.0", map[string]string{"rules.yaml": "r: 1\n"})
	_, _, err := Newest(t.Context(), w.Ports().Medium, "example.com/book")
	if err == nil || !strings.Contains(err.Error(), "name the version") {
		t.Fatalf("Newest of a git source = %v; want the refusal naming the version", err)
	}
}
