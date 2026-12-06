package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestResolveRefusesAParentNotAtThePinAndEndsNotReadyPastTwoLayers: resolve
// on the binary, over fixture-base with its parent fetched into the releases
// cache. Held to another content hash after the fetch, the cached parent is
// refused, exit 5, naming the mismatch and the field, and fetching it again
// is not what the run says to do. A parent release that extends a rulebook of
// its own ends not ready, exit 4, naming the third layer, at 80 columns
// against its golden. The refusal has no golden: it names the parent's
// source, here a test's temp folder, whose length moves its wrapping from one
// machine to the next. Risk: a resolve that
// lists a parent its maintainer never gave the hash of, or one that lists a
// three-layer chain as two.
func TestResolveRefusesAParentNotAtThePinAndEndsNotReadyPastTwoLayers(t *testing.T) {
	t.Parallel()
	t.Run("another hash", func(t *testing.T) {
		t.Parallel()
		dir, env := overlayRepo(t), ruleEnv(t)
		shortFolders(t, env)
		source, hash := parentRepo(t, env, parentBundle(t))
		pinParent(t, dir, source, hash)
		fetchParent(t, dir, env)
		id := read(t, dir, "rulebook.yaml")
		write(t, dir, "rulebook.yaml", strings.Replace(id, hash, "sha256:"+strings.Repeat("0", 64), 1))
		r := run(t, dir, env, "resolve")
		ends(t, "resolve over a parent at another hash", r, 5, "refused", "hash-mismatch")
		says(t, "resolve over a parent at another hash", r, "rulebook.yaml: extends.content_hash is sha256:"+strings.Repeat("0", 64))
		if strings.Contains(r.stdout+r.stderr, "--apply") {
			t.Errorf("a refused parent sends the person to fetch it again:\n%s%s", r.stdout, r.stderr)
		}
	})
	t.Run("a third layer", func(t *testing.T) {
		t.Parallel()
		const at = "\"identity\": {\n    \"format\": 1,"
		b := parentBundle(t)
		if !strings.Contains(b, at) {
			t.Fatalf("the stand-in's identity no longer opens with %q", at)
		}
		b = strings.Replace(b, at, "\"identity\": {\n    \"extends\": {\n      \"content_hash\": \"sha256:"+strings.Repeat("a", 64)+
			"\",\n      \"rulebook\": \"fixture-grand\",\n      \"version\": \"2.0.0\"\n    },\n    \"format\": 1,", 1)
		dir, env := overlayRepo(t), ruleEnv(t)
		shortFolders(t, env)
		source, hash := parentRepo(t, env, b)
		pinParent(t, dir, source, hash)
		fetchParent(t, dir, env)
		env["COLUMNS"] = "80"
		env["GRAGAS_NAMES_FILE"] = ""
		r := run(t, dir, env, "resolve")
		ends(t, "resolve over a parent that extends another", r, 4, "not ready")
		says(t, "resolve over a parent that extends another", r, "a chain past two layers is not resolved yet: the parent fixture-parent 0.9.0 extends fixture-grand 2.0.0")
		uitest.Golden(t, "resolve-past-two-layers-80", transcript([]string{"resolve"}, r))
	})
}
