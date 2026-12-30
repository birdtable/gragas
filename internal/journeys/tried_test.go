package journeys

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestTheTriedRulebookTranscripts: check, explain, status and query over a
// rulebook folder tried in a project, at 80 columns, each held by a golden.
// Risk: what a run says of the folder it read, and of what it did not look at,
// changes with no golden to show it.
func TestTheTriedRulebookTranscripts(t *testing.T) {
	t.Parallel()
	dir := projectRepo(t, "gate")
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"tried-check-80", []string{"check", "--try-rulebook", "book"}},
		// the project as an argument, the rulebook's folder still read from here
		{"tried-check-folder-80", []string{"check", ".", "--try-rulebook", "book"}},
		{"tried-explain-80", []string{"explain", "go.errors.1", "--try-rulebook", "book"}},
		{"tried-status-80", []string{"status", "--try-rulebook", "book"}},
		{"tried-query-80", []string{"query", "--file", "go.mod", "--try-rulebook", "book"}},
	} {
		if tc.args[0] == "query" {
			// a query takes the digest of the rulebook's files from git, so the
			// stand-in .git is made a repository
			if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, env, "init", "-q")
			gittest.SetConfig(t, dir, "gc.auto", "0")
			gittest.SetConfig(t, dir, "maintenance.auto", "false")
		}
		said := oneFirstLine(transcript(tc.args, run(t, dir, env, tc.args...)))
		// where the temporary folder is a link, the run names what it points at
		// On Windows it is said with forward slashes.
		if named, err := filepath.EvalSymlinks(dir); err == nil {
			for _, path := range []string{named, filepath.ToSlash(named), filepath.ToSlash(dir)} {
				if path != dir {
					said = strings.ReplaceAll(said, path, "<repo>")
				}
			}
		}
		uitest.Golden(t, tc.name, scrub(said, dir))
	}
}

// firstLine is a tried run's first line as it wraps, which moves with the
// length of the project's path.
var firstLine = regexp.MustCompile(`(?s)the folder the pin names was not used:.*?rulebook\s+folder\s+book`)

// oneFirstLine is s with that line joined.
func oneFirstLine(s string) string {
	return firstLine.ReplaceAllStringFunc(s, func(l string) string { return strings.Join(strings.Fields(l), " ") })
}

// TestATriedCheckOfAnotherFolderNamesBothFoldersFirst: the line that names the
// two folders comes before the one that says where lines are typed, and the
// rulebook is read from the working folder, which alone holds it.
// Risk: a run of an unreleased rulebook opens with another sentence, or reads
// a folder of the same name in the project.
func TestATriedCheckOfAnotherFolderNamesBothFoldersFirst(t *testing.T) {
	t.Parallel()
	dir := projectRepo(t, "gate")
	// the folder its pin names is there, for its plugins, and is no rulebook
	// a run could read
	put(t, filepath.Join(dir, "other"), map[string]string{".gragas/pin.json": bookPin, "go.mod": "module example.org/other\n", "book/rulebook.yaml": "not: a rulebook\n"})
	env := ruleEnv(t)

	for _, folder := range []string{"none", "go.mod"} {
		if got := run(t, dir, env, "check", folder); got.code != 2 {
			t.Errorf("check %s: exit %d, want a usage refusal:\n%s%s", folder, got.code, got.stdout, got.stderr)
		}
	}

	got := run(t, dir, env, "check", "other", "--try-rulebook", "book")
	said := strings.Join(strings.Fields(got.stdout+got.stderr), " ")
	first := strings.Index(said, "the folder the pin names was not used:")
	then := strings.Index(said, "The lines this run prints are typed in other,")
	if first < 0 || then < first {
		t.Errorf("want the line of both folders, then where lines are typed:\n%s%s", got.stdout, got.stderr)
	}
	// the rule of the book in the working folder was judged
	if !strings.Contains(said, "go.errors.1") && got.code != 0 {
		t.Errorf("exit %d, the rulebook was not read:\n%s%s", got.code, got.stdout, got.stderr)
	}
}
