package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestCheckSaysAHookAFreshCloneDoesNotStart: the built binary, over a real git
// repository whose tracked lefthook file holds pre-push and whose hooks nobody
// installed, says that git does not start it and gives lefthook's own line.
// The line is compared as text and is not run.
//
// Risk: a clone that runs none of the project's hooks and is told nothing.
func TestCheckSaysAHookAFreshCloneDoesNotStart(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	book := plus(projectBook(), map[string]string{"tags.jsonl": vTags + `{"description":"Gates","dimension_id":"part","name":"Gates","position":4,"tag_id":"gates"}
`, "tag_relations.jsonl": vRelations + `{"related_tag_id":"language","relation":"implies","tag_id":"gates"}
`})
	dir := projectRepoOf(t, book, onePin(`"name":"example","source":"book"`, `"part:go","part:gates"`), "gate")
	// the folder stands in for a repository until here
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	r := run(t, dir, env, "check", "--json")
	for _, want := range []string{"git does not start pre-push in this clone", `"lefthook install"`} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("a clone with no hook installed: the answer lacks %q\n%s%s", want, r.stdout, r.stderr)
		}
	}
}
