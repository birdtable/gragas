package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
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
	onRunnerAlone(t, configtest.Inherited(), args)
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

// Risk: the page of a release lacks that release's health or changelog.
func TestExplorerWritesAPinnedReleaseInTheStandalonePage(t *testing.T) {
	t.Parallel()
	dir, env, releases := releasedBookAt(t)
	pinned := []string{"-releases", releases}
	// the child reads the releases it has fetched, from the folder
	ends(t, "fetch", crashRun(t, dir, env, pinned, "fetch", "--apply"), 0, "done")
	ends(t, "standalone", crashRun(t, dir, env, pinned, "explorer", "--packaging", "standalone", "--out", "standalone"), 0, "done")
	page := read(t, dir, "standalone/index.html")
	for _, want := range []string{
		`"released":true`,
		`"changelog":[{"version":"1.0.0"`, `"entity":"go.errors.1","change":"added"`, `"health":[{"name":"rules-held"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the standalone page lacks %s:\n%s", want, page)
		}
	}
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
