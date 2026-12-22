package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// The one long path of docs.
//
// Risk: an accepted export changed by hand passes check, or the next export
// does not put it right.
// Owner: explorer.
// Reason: the yes, the history line, the manifest and check meet only in the
// built binary, over a real git folder.
func TestADocsExportIsAcceptedEditedAndChecked(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
		t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase

	export := []string{"docs", "--profile", "markdown", "--out", "pages"}
	ends(t, "the first export", run(t, dir, env, export...), 1, "leaves out")
	ends(t, "the yes", run(t, dir, env, append(export, "--accept-omissions", "--apply")...), 0, "done")
	ends(t, "the export after the yes", run(t, dir, env, export...), 0, "done")
	commitAll(t, dir, env)
	clean := func(what string) {
		t.Helper()
		r := run(t, dir, env, "check", "--fail-on", "rendering-edited,rendering-stale,rendering-missing")
		if r.code != 0 || strings.Contains(r.stdout, "rendering-") || strings.Contains(r.stdout, "not judged") {
			t.Errorf("%s: exit %d\n%s%s", what, r.code, r.stdout, r.stderr)
		}
	}
	clean("check of the accepted export")

	_, listed, _ := strings.Cut(read(t, dir, "pages/rendering-manifest.json"), `"path": "`)
	name, _, _ := strings.Cut(listed, `"`)
	page := "pages/" + name
	write(t, dir, page, read(t, dir, page)+"changed by hand\n")
	ends(t, "check of an edited page", run(t, dir, env, "check"), 0, "rendering-edited")
	ends(t, "check told to fail on it", run(t, dir, env, "check", "--fail-on", "rendering-edited"), 1, name)

	ends(t, "the next export", run(t, dir, env, export...), 0, "done")
	clean("check after the next export")
}
