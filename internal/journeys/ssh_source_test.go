package journeys

import (
	"os"
	"path/filepath"
	"testing"
)

// sourcesKey names the folder TestASourceOfTwoReleasesIsMadeToBeServed leaves
// its repositories in, for a run that serves them; without it the folder is
// the test's own.
const sourcesKey = "JOURNEY_SOURCES"

// sourcesOut is that folder, read before TestMain: the isolated environment the
// tests run in does not keep the variable.
var sourcesOut = os.Getenv(sourcesKey)

// TestASourceOfTwoReleasesIsMadeToBeServed: gragas release builds two releases
// of the base fixture, with no plugin, and they are published to two bare
// repositories as a rulebook's owner has them: first.git before the second
// release is out, and next.git after it. Beside them stand the rulebook's name
// and each release's version and content hash, a file each, so a run that
// serves the repositories knows what it is to fetch. Risk: a server that is
// asked for a release nobody built.
func TestASourceOfTwoReleasesIsMadeToBeServed(t *testing.T) {
	t.Parallel()
	out := sourcesOut
	if out == "" {
		out = t.TempDir()
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	taskBound(t, source)
	first := source.release(t, "")
	gitIn(t, out, env, "clone", "-q", "--bare", source.bare, filepath.Join(out, "first.git"))
	source.moveOn(t, "")
	next := source.release(t, first.folder)
	if next.version == first.version || next.fingerprint == first.fingerprint {
		t.Fatalf("the second release is %s at %s, as the first", next.version, next.fingerprint)
	}
	gitIn(t, out, env, "clone", "-q", "--bare", source.bare, filepath.Join(out, "next.git"))
	put(t, out, map[string]string{
		"name":          first.name + "\n",
		"first.version": first.version + "\n",
		"first.sum":     first.fingerprint + "\n",
		"next.version":  next.version + "\n",
		"next.sum":      next.fingerprint + "\n",
	})
}
