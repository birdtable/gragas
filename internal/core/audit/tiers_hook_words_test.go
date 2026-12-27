package audit

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestTheMissingHookSaysWhereGitRunsOne: the finding that asks for a hook file
// says what a person has to know before git runs the one they make.
//
// Risk: the person makes the file and it never runs.
func TestTheMissingHookSaysWhereGitRunsOne(t *testing.T) {
	t.Parallel()
	found := CheckTiers(TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  pre-push:\n    cmds: [go vet ./...]\n")}},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers:   Tiers{Tiers: []Tier{{Name: "pre-push"}}, Hook: []string{"hooks/pre-push"}, Rules: TierRules{Tier: "t.1", Hook: "t.hook"}},
	}).Findings
	said := ""
	for _, f := range found {
		if f.Key == "pre-push hook" {
			said = f.Missing
		}
	}
	for _, fact := range []string{
		"only once core.hooksPath names that folder",
		"the setting moves every hook, so the pre-commit hook goes there too",
		"a hook in .git/hooks is not in the repository, so it doesn't count",
	} {
		if !strings.Contains(said, fact) {
			t.Errorf("the finding lacks %q: %q", fact, said)
		}
	}
}
