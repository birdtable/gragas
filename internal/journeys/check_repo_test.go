package journeys

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// The three repository checks below a pin: the names, the
// tracked files and the counts, as the project check lists them.

// repoBook is projectBook whose go rules bind the five keys the three checks
// judge under, each an active rule at rung 0, and no task.
func repoBook() map[string]string {
	var rules strings.Builder
	for i, key := range []string{"names", "link", "fold", "debt", "directive"} {
		fmt.Fprintf(&rules, `{"id":"go.errors.%d","statement":"Hold %s.","strength":"must","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"gragas","target":"config","entry":"%s","severity":"error","rung":0,"run_point":"push"}]}`+"\n", i+1, key, key)
	}
	return plus(projectBook(), map[string]string{rulesFile: rules.String(), "tools.jsonl": toolRows("gragas")})
}

// repoProject is a project in a git repository of its own that pins repoBook
// beside it and holds the tier contract (the core's clean Taskfile and hook),
// so the only findings of a run are the three checks'. Its one commit holds
// a.go and notes.md and is the branch the environment names as the base ref;
// the names list of the environment holds the one name zorbquux.
func repoProject(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = testenv.TempDir(t), ruleEnv(t)
	copyTree(t, filepath.Join(moduleRoot(), "internal", "core", "api", "testdata", "tiers", "clean"), dir)
	files := map[string]string{
		".gragas/pin.json": bookPin,
		"a.go":             "package p\n",
		"notes.md":         "Notes of the project.\n",
	}
	for name, body := range repoBook() {
		files["book/"+name] = body
	}
	maps.Copy(files, followedWiring())
	put(t, dir, files)
	filestest.WriteProgram(t, filepath.Join(dir, "hooks", "pre-push"), []byte(heldHook(t)))
	list := filepath.Join(filestest.Private(t), "list.txt")
	filestest.WriteFile(t, list, []byte("zorbquux\n"))
	env["GRAGAS_NAMES_FILE"], env["GRAGAS_BASE_REF"] = list, gateBase
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	gitIn(t, dir, env, "add", "--chmod=+x", "hooks/pre-push") // a disk may hold no such bit
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	return dir, env
}

// repoCases is, for each of the three checks, the kind of its finding and
// the one change past the base that the check finds: a name of the list in a
// tracked text, a symbolic link in the index, and a directive the merge base
// does not have.
func repoCases() []struct {
	kind  string
	plant func(t *testing.T, dir string, env map[string]string)
} {
	return []struct {
		kind  string
		plant func(t *testing.T, dir string, env map[string]string)
	}{
		{"names", func(t *testing.T, dir string, env map[string]string) {
			t.Helper()
			put(t, dir, map[string]string{"notes.md": "Notes of the project.\nAsk zorbquux about the rest.\n"})
			commitAll(t, dir, env)
		}},
		{"tracked-files", func(t *testing.T, dir string, env map[string]string) {
			t.Helper()
			// The link is an entry of the index alone, its text the blob of
			// notes.md's name: no link is made in the work tree, which not
			// every system lets a test make.
			put(t, dir, map[string]string{"target.txt": "notes.md"})
			id := strings.TrimSpace(gitIn(t, dir, env, "hash-object", "-w", "target.txt"))
			if err := os.Remove(filepath.Join(dir, "target.txt")); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, env, "update-index", "--add", "--cacheinfo", "120000,"+id+",notes.lnk")
		}},
		{"counts", func(t *testing.T, dir string, env map[string]string) {
			t.Helper()
			put(t, dir, map[string]string{"a.go": "package p\n\n//nolint:errcheck\nvar x = 1\n"})
			commitAll(t, dir, env)
		}},
	}
}

// TestCheckBelowAPinListsTheThreeRepositoryChecks: the built binary, in a
// project whose pinned part binds the names, the tracked files and the counts,
// lists a finding of each under its kind, ends 1 for a name or a tracked file
// and done for a count; --json holds the same findings as entries of the one
// findings list. A project with none of the three wrong ends done, with no
// finding.
// Risk: a check wired to nothing, which passes a name, a link or a directive.
func TestCheckBelowAPinListsTheThreeRepositoryChecks(t *testing.T) {
	t.Parallel()
	clean, env := repoProject(t)
	if r := run(t, clean, env, "check"); r.code != 0 || !strings.Contains(r.stdout, "0 findings") {
		t.Errorf("the control: exit %d, want done with no finding\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, c := range repoCases() {
		dir, env := repoProject(t)
		c.plant(t, dir, env)
		code := 1
		if c.kind == "counts" {
			code = 0
		}
		r := run(t, dir, env, "check")
		if r.code != code || !strings.Contains(r.stdout, c.kind) || !strings.Contains(r.stdout, "1 finding") || strings.Contains(r.stdout+r.stderr, "zorbquux") {
			t.Errorf("%s: exit %d, want %d with the finding listed and no name said\n%s%s", c.kind, r.code, code, r.stdout, r.stderr)
		}
		doc := run(t, dir, env, "check", "--json")
		if doc.code != code || !strings.Contains(doc.stdout, `"kind": "`+c.kind+`"`) || strings.Contains(doc.stdout+doc.stderr, "zorbquux") {
			t.Errorf("%s --json: exit %d, want %d with a finding of the kind and no name\n%s%s", c.kind, doc.code, code, doc.stdout, doc.stderr)
		}
	}
}

// TestTheRepositoryCheckScreensAreGoldens: each of the three checks below a
// pin, with its finding at 80, 60 and 40 columns and without one at 80:
// twelve screens, each against a golden written only with -update
// by a person who reads the diff (cli.look.6). Risk: a finding whose place or
// rule wraps badly or drifts unseen, or a name printed by the check for names.
func TestTheRepositoryCheckScreensAreGoldens(t *testing.T) {
	t.Parallel()
	for _, c := range repoCases() {
		for _, s := range []struct {
			name, cols string
			found      bool
		}{{"finding-80", "80", true}, {"finding-60", "60", true}, {"finding-40", "40", true}, {"done-80", "80", false}} {
			t.Run(c.kind+"-"+s.name, func(t *testing.T) {
				t.Parallel()
				dir, env := repoProject(t)
				if s.found {
					c.plant(t, dir, env)
				}
				env["COLUMNS"] = s.cols
				r := run(t, dir, env, "check")
				got := fmt.Sprintf("$ gragas check\n--- stdout\n%s--- stderr\n%s", r.stdout, r.stderr)
				uitest.Golden(t, "project-"+c.kind+"-"+s.name, scrub(got, dir))
			})
		}
	}
}
