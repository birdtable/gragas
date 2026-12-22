package journeys

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// standinRun runs args in dir in the crash child, which holds a stand-in
// explorer copy, with env's own settings and folders, so it reads the releases
// that env has fetched.
func standinRun(t *testing.T, dir string, env map[string]string, args ...string) result {
	t.Helper()
	env = maps.Clone(env)
	env["COLUMNS"], env["GRAGAS_GIT"] = "200", journeyGit(t)
	placedEnv := placed(env)
	kv := make([]string, 0, len(placedEnv))
	for _, k := range slices.Sorted(maps.Keys(placedEnv)) {
		kv = append(kv, k+"="+placedEnv[k])
	}
	res := testenv.Build("cmd/gragas-crash").Dir(dir).Env(kv...).Run(append([]string{"run", "-cached", "--"}, args...)...)
	return result{stdout: string(res.Stdout), stderr: string(res.Stderr), code: res.Code}
}

// Risk: a project's report that the built page leaves out, or one that goes
// into the packaging a host page frames; a release's page that holds no
// changelog or health of that release.
func TestExplorerWritesAPinnedReleaseWithTheReportInTheStandalonePageAlone(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	write(t, dir, ".gragas/report.json", `{"planted":"here-marker"}`)
	for _, packaging := range []string{"standalone", "iframe"} {
		ends(t, packaging, standinRun(t, dir, env, "explorer", "--packaging", packaging, "--out", packaging), 0, "done")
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
	ends(t, "a report that is not JSON", standinRun(t, dir, env, "explorer", "--packaging", "standalone", "--out", "broken"), 4,
		"not ready", "is not JSON: remove the file")
}
