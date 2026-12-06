package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// TestTheStatusGoldens: status in a project that pins a folder of its
// repository, as a pipe at 80, 60 and 40 columns, each against its golden,
// written only with -update by a person who reads the diff (cli.look.8).
// Risk: an answer that changes shape unseen, with no golden to show it.
func TestTheStatusGoldens(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	for _, cols := range []string{"80", "60", "40"} {
		t.Run("status-"+cols, func(t *testing.T) {
			e := map[string]string{"COLUMNS": cols}
			maps.Copy(e, env)
			r := run(t, dir, e, "status")
			got := "$ gragas status\n--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
			uitest.Golden(t, "status-"+cols, strings.ReplaceAll(got, dir, "<project>"))
		})
	}
}

// TestTheStatusCaseGoldens: status at 80 columns in each project the Done-when
// of the command names beside the pinned and clean one above: a pin of an
// archived rulebook, a release the withdrawn list names, a project with no pin
// (ends not ready, exit 4), and a release whose source is out of reach and
// whose last fetch is old, so the withdrawn list is not checked. Each against
// its golden, written only with -update by a person who reads the diff
// (cli.look.8). Every date in them is one the journey wrote.
// Risk: a standing that changes shape unseen, with no golden to show it.
func TestTheStatusCaseGoldens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		build func(t *testing.T, env map[string]string) string
	}{
		{"archived", func(t *testing.T, _ map[string]string) string {
			t.Helper()
			book := projectBook()
			book["rulebook.yaml"] = strings.Replace(book["rulebook.yaml"], "kind: base", "kind: archived", 1)
			return projectRepoOf(t, book, "rulebook: example\nsource: book\nparts: [go]\nformat: 1\n", "gate")
		}},
		{"withdrawn", func(t *testing.T, env map[string]string) string {
			t.Helper()
			withdrawnAgeAtItsMost(t, env)
			dir, _ := releaseProject(t, env)
			stateFileOf(t, dir, "format: 1\nlast_fetch: \"2026-12-01\"\nwithdrawn:\n  - 1.0.0\n")
			return dir
		}},
		{"unpinned", func(t *testing.T, _ map[string]string) string {
			t.Helper()
			dir := t.TempDir()
			filestest.WriteFile(t, filepath.Join(dir, ".git"), []byte("gitdir: elsewhere\n"))
			return dir
		}},
		{"offline", func(t *testing.T, env map[string]string) string {
			t.Helper()
			dir, source := releaseProject(t, env)
			stateFileOf(t, dir, "format: 1\nlast_fetch: \"2020-01-01\"\n")
			if err := os.RemoveAll(source); err != nil {
				t.Fatal(err)
			}
			return dir
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			env := ruleEnv(t)
			dir := c.build(t, env)
			e := map[string]string{"COLUMNS": "80"}
			maps.Copy(e, env)
			r := run(t, dir, e, "status")
			got := "$ gragas status\n"
			if r.code != 0 {
				got += "--- exit " + strconv.Itoa(r.code) + "\n"
			}
			got += "--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
			got = strings.ReplaceAll(got, dir, "<project>")
			if _, err := os.Stat(filepath.Join("testdata", "status-"+c.name+"-80.golden")); err != nil {
				t.Logf("GOLDEN-DUMP-BEGIN %s\n%s\nGOLDEN-DUMP-END", c.name, strings.TrimRight(got, " \n"))
			}
			uitest.Golden(t, "status-"+c.name+"-80", got)
		})
	}
}
