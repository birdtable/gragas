package coreapi_test

import (
	"errors"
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
// lacks, and writes nothing.
// Risk: a person told to give a content hash, for a tag that holds no bundle.
func TestInitOverASourceWithNoBuiltReleaseNamesGragasRelease(t *testing.T) {
	t.Parallel()
	sum := porttest.TreeSum(sourceTree())
	for name, c := range map[string]struct {
		message string
		cause   release.Cause
	}{
		"a lightweight tag":        {"", release.TagNotAnnotated},
		"a first line of its own":  {"the source at 0.9.1\n", release.TagMessageBad},
		"no fingerprint":           {"release fixture-parent 0.9.1\n", release.HashEmpty},
		"a fingerprint, no bundle": {porttest.TagMessage("fixture-parent", "0.9.1", sum), release.FileMissing},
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
			ref, ok := errors.AsType[*release.Refused](out.Cause)
			if out.Word == model.Done || !ok || ref.Cause != c.cause || !strings.Contains(out.Cause.Error(), release.MadeFirst) {
				t.Errorf("ends %s, %v; want it %s, saying %q", out.Word, out.Cause, c.cause, release.MadeFirst)
			}
			if got := filesOf(t, w, root); len(got) != 0 {
				t.Errorf("a refused release left %v", got)
			}
		})
	}
}
