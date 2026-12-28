package audit

import (
	"testing"
	"testing/fstest"
)

// TestATaskfileWithAKeyByAliasIsAFinding: the tier contract does not pass over
// a Taskfile whose tasks it may name otherwise than go-task does. Risk: the
// check judges one task's commands, the task that runs is another, and the
// check ends on 0.
func TestATaskfileWithAKeyByAliasIsAFinding(t *testing.T) {
	t.Parallel()
	const taskfile = "version: '3'\nx-name: &x pre-push\ntasks:\n  pre-push:\n    cmds: ['true']\n  *x :\n    cmds:\n      - gofmt -l .\n"
	res := CheckTiers(TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(taskfile)}},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers: Tiers{
			Tiers: []Tier{{Name: "pre-push", Members: []Member{{ID: "gofmt", Rule: "t.3", All: []string{"gofmt"}}}}},
			Rules: TierRules{Tier: "t.1", Runs: "t.2"},
		},
	})
	if len(res.Findings) != 1 || res.Findings[0].Rule != "t.1" || res.Findings[0].Line != 6 {
		t.Fatalf("findings = %+v, not checked = %+v", res.Findings, res.NotChecked)
	}
}
