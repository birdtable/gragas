package audit

import (
	"testing"
	"testing/fstest"
)

// TestATaskfileWithAnAnchorIsReadAndOneThatExpandsWithoutEndIsNot: go-task
// reads an anchor, and a project shares a vars block between tasks with one, so
// the tier read is held to the tasks' members and not left unread. A document
// of aliases of aliases is still not read, with the reason in the row. Planted:
// the read once refused every anchor, and the first case was the not-checked
// row "the anchor &tools lets another place stand for this value".
func TestATaskfileWithAnAnchorIsReadAndOneThatExpandsWithoutEndIsNot(t *testing.T) {
	t.Parallel()
	const shared = "version: '3'\nx-tools: &tools\n  GO: go\ntasks:\n  pre-push:\n    vars: *tools\n    cmds:\n      - gofmt -l .\n"
	bomb := "version: '3'\nl0: &l0 lol\n"
	prev := "l0"
	for _, n := range []string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9"} {
		bomb += n + ": &" + n + " [*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + ",*" + prev + "]\n"
		prev = n
	}
	bomb += "tasks:\n  pre-push:\n    cmds:\n      - gofmt -l .\n"
	for name, c := range map[string]struct {
		taskfile string
		read     bool
	}{
		"an anchor shared by a task's vars":  {shared, true},
		"aliases of aliases past the budget": {bomb, false},
		"a merge key in a task":              {"version: '3'\nx-t: &t {cmds: [gofmt -l .]}\ntasks:\n  pre-push:\n    <<: *t\n", true},
		"a merge key under env, not merged":  {"version: '3'\nx-env: &env {A: b}\ntasks:\n  pre-push:\n    env:\n      <<: *env\n    cmds: [gofmt -l .]\n", false},
	} {
		in := TierInput{
			Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(c.taskfile)}},
			Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers: Tiers{
				Tiers: []Tier{{Name: "pre-push", Members: []Member{{ID: "gofmt", Rule: "t.3", All: []string{"gofmt"}}}}},
				Rules: TierRules{Tier: "t.1", Runs: "t.2"},
			},
		}
		res := CheckTiers(in)
		unread := 0
		for _, n := range res.NotChecked {
			if !n.Partial {
				unread++
			}
		}
		if got := unread == 0; got != c.read {
			t.Errorf("%s: read = %v, want %v (not checked: %v)", name, got, c.read, res.NotChecked)
		}
	}
}

// TestATaskfileWithNoKeysSaysWhatToWrite: a list, a word or nothing at all is
// no Taskfile, and its row has a line and what to write. Risk: the Next line
// sends its reader to a line the ending does not name.
func TestATaskfileWithNoKeysSaysWhatToWrite(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"a list": "- a\n", "a word": "a\n", "nothing": ""} {
		res := CheckTiers(TierInput{
			Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(text)}},
			Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers:   Tiers{Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1", Runs: "t.2"}},
		})
		const want = "Taskfile.yml cannot be read as a mapping: line 1: it holds no keys; write them at its top, as version: '3'"
		if len(res.NotChecked) == 0 || res.NotChecked[0].Why != want {
			t.Errorf("%s: %+v, want %q", name, res.NotChecked, want)
		}
	}
}
