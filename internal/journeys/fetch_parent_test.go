package journeys

import (
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestFetchInARulebookPlansTheParentThenFetchesItForResolve: the built
// binary in an overlay whose parent the releases cache does not hold. fetch
// without --apply names the parent its rulebook.yaml pins, the fetch it would
// make, and the line that makes it, and fetches nothing; resolve ends not
// ready naming that line. With the parent pinned to a release on this
// machine, fetch --apply fills the cache, resolve then ends done with the
// parent as its first layer, and a second fetch has nothing to do. The plan
// is shown at 80 columns over the fixture's own pin; the apply as one JSON
// document, the release's source path, which moves with the machine, as
// <parent>. Risk: a plan that fetches, a fetch by a second path resolve does
// not read, or a not-ready line that names no command which fetches.
func TestFetchInARulebookPlansTheParentThenFetchesItForResolve(t *testing.T) {
	t.Parallel()
	dir, env := overlayRepo(t), ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""

	plan := run(t, dir, env, "fetch")
	ends(t, "fetch without --apply", plan, 0, "done", "fetch release 0.9.0 of fixture-parent", "nothing was fetched yet", "gragas fetch --apply")
	if cachedParent(t, env) {
		t.Fatalf("fetch without --apply fetched the parent\n%s%s", plan.stdout, plan.stderr)
	}
	uitest.Golden(t, "fetch-parent-plan-80", transcript([]string{"fetch"}, plan))
	ends(t, "resolve before the fetch", run(t, dir, env, "resolve"), 4, "not ready", "gragas fetch --apply")

	source := localParent(t, dir, env)
	ends(t, "fetch without --apply of the local parent", run(t, dir, env, "fetch"), 0, "nothing was fetched yet")
	if cachedParent(t, env) {
		t.Fatal("fetch without --apply fetched the local parent")
	}
	args := []string{"fetch", "--apply", "--json"}
	applied := run(t, dir, env, args...)
	if applied.code != 0 || !strings.Contains(applied.stdout, `"state": "placed"`) || !cachedParent(t, env) {
		t.Fatalf("fetch --apply: exit %d, cached %v\n%s%s", applied.code, cachedParent(t, env), applied.stdout, applied.stderr)
	}
	// the list was read live from the parent: the commit and the day move
	moving := regexp.MustCompile(`"(commit|last_fetch)": "[0-9a-f-]{10,64}"`)
	out := moving.ReplaceAllString(strings.ReplaceAll(scrub(transcript(args, applied), ""), source, "<parent>"), `"$1": "<$1>"`)
	uitest.Golden(t, "fetch-parent-apply-json", out)

	r := run(t, dir, env, "resolve")
	if r.code != 0 || !strings.Contains(r.stdout, "layers, root first: fixture-parent") {
		t.Fatalf("resolve after the fetch: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	ends(t, "a second fetch", run(t, dir, env, "fetch", "--apply"), 0, "nothing to do", "match its digest list")
}
