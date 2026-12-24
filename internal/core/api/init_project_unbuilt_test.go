package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitOverASourceWithNoBuiltReleaseNamesGragasRelease: the newest tag of
// the source was made before gragas release, and init is given what the line
// for an old pin gives, with no version and no content hash. The answer names
// gragas release and that the owner makes a release first, whatever the tag
// lacks, and writes nothing. Where the tag states the fingerprint and only
// rulebook.json is missing, it says that alone and asks for a newer release.
// Risk: a person told to give a content hash, for a tag that holds no bundle.
func TestInitOverASourceWithNoBuiltReleaseNamesGragasRelease(t *testing.T) {
	t.Parallel()
	const built = "ask the maintainer of fixture-parent for a release made with gragas release"
	sum := porttest.TreeSum(sourceTree())
	for name, c := range map[string]struct {
		message string
		cause   release.Cause
		says    string
		next    string
	}{
		"a lightweight tag":       {"", release.TagNotAnnotated, release.MadeFirst, built},
		"a first line of its own": {"the source at 0.9.1\n", release.TagMessageBad, release.MadeFirst, built},
		"no fingerprint":          {"release fixture-parent 0.9.1\n", release.HashEmpty, release.MadeFirst, built},
		"a fingerprint, no bundle": {porttest.TagMessage("fixture-parent", "0.9.1", sum), release.FileMissing, release.NoTable,
			"take a newer release of fixture-parent, or ask its maintainer for one (the release notes of gragas say how a project on an older one is moved)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := projectInitWorldOf(t, sourceTree(), "")
			w.SeedRelease(bookFrom, "v0.9.1", sourceTree())
			if c.message != "" {
				w.SeedTag(bookFrom, "v0.9.1", strings.Repeat("ab", 20), c.message)
			}
			w.CommitTip(bookFrom, "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
			newest, _, err := coreapi.NewestRelease(t.Context(), w.Ports(), bookFrom)
			if err != nil || newest != "0.9.1" {
				t.Fatalf("the newest release = %q, %v", newest, err)
			}
			f.Version, f.ContentHash = newest, ""
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil {
				t.Fatalf("ends %s, %v; want it refused", out.Word, out.Cause)
			}
			if said := out.Refusal.Observed(); !strings.Contains(said, "refused ("+string(c.cause)+")") || !strings.Contains(said, c.says) {
				t.Errorf("the refusal says %q; want it %s, saying %q", said, c.cause, c.says)
			}
			if next := strings.Join(out.Refusal.Steps(), "\n"); next != c.next {
				t.Errorf("the next step is %q", next)
			}
			if got := filesOf(t, w, root); len(got) != 0 {
				t.Errorf("a refused release left %v", got)
			}
		})
	}
}
