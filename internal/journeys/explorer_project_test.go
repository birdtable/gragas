package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// standinRun is crashRun with no flag of its own.
func standinRun(t *testing.T, dir string, env map[string]string, args ...string) result {
	t.Helper()
	return crashRun(t, dir, env, nil, args...)
}

// crashRun runs args in dir in the crash child, which holds a stand-in
// explorer copy, with env's own settings and folders; flags go to the child
// before them.
func crashRun(t *testing.T, dir string, env map[string]string, flags []string, args ...string) result {
	t.Helper()
	env = maps.Clone(env)
	env["COLUMNS"] = "200"
	placedEnv := placed(env)
	kv := make([]string, 0, len(placedEnv))
	for _, k := range slices.Sorted(maps.Keys(placedEnv)) {
		kv = append(kv, k+"="+placedEnv[k])
	}
	res := testenv.Build("cmd/gragas-crash").Dir(dir).Env(kv...).Run(slices.Concat([]string{"run"}, flags, []string{"--"}, args)...)
	return result{stdout: string(res.Stdout), stderr: string(res.Stderr), code: res.Code}
}

// Risk: a project's report that the built page leaves out, or one that goes
// into the packaging a host page frames; a release's page that holds no
// changelog or health of that release.
func TestExplorerWritesAPinnedReleaseWithTheReportInTheStandalonePageAlone(t *testing.T) {
	t.Parallel()
	dir, env, releases := releasedBookAt(t)
	pinned := []string{"-releases", releases}
	// the child reads the releases it has fetched, from the folder
	ends(t, "fetch", crashRun(t, dir, env, pinned, "fetch", "--apply"), 0, "done")
	write(t, dir, ".gragas/report.json", `{"planted":"here-marker"}`)
	for _, packaging := range []string{"standalone", "iframe"} {
		ends(t, packaging, crashRun(t, dir, env, pinned, "explorer", "--packaging", packaging, "--out", packaging), 0, "done")
	}
	page := read(t, dir, "standalone/index.html")
	for _, want := range []string{
		"here-marker", `"released":true`,
		`"changelog":[{"version":"1.0.0"`, `"entity":"go.errors.1","change":"added"`, `"health":[{"name":"rules-held"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the standalone page lacks %s:\n%s", want, page)
		}
	}
	for name, body := range tree(t, filepath.Join(dir, "iframe")) {
		if strings.Contains(body, "here-marker") || name == "report.json" {
			t.Errorf("the iframe holds the report in %s", name)
		}
	}
	// no command writes the report yet, so the refusal names none
	write(t, dir, ".gragas/report.json", "{")
	ends(t, "a report that is not JSON", crashRun(t, dir, env, pinned, "explorer", "--packaging", "standalone", "--out", "broken"), 4,
		"not ready", "is not JSON: remove the file")
}

// Risk: a folder with no page in it, or with a page that refuses its own rows,
// passed off as the explorer.
func TestExplorerWithNoCopyOfItsOwnVersionWritesNothing(t *testing.T) {
	t.Parallel()
	dir, env := docsBook(t), ruleEnv(t)
	for copyOf, says := range map[string]string{
		"none":   "built without the explorer",
		"v9.9.9": "was built for v9.9.9",
	} {
		ends(t, copyOf, crashRun(t, dir, env, []string{"-copy", copyOf}, "explorer", "--packaging", "standalone", "--out", copyOf), 4, "not ready", says)
		if _, err := os.Stat(filepath.Join(dir, copyOf)); !os.IsNotExist(err) {
			t.Errorf("%s: the folder was made: %v", copyOf, err)
		}
	}
}
