package model_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestNoLockAllowsNoAgent: with no lock the agent opt-in is empty, so a check
// reads no agent's file; with one it is the lock's, hook files and all.
// Planted failure: a missing lock read as some folder allowed, or the hook
// rows dropped.
func TestNoLockAllowsNoAgent(t *testing.T) {
	t.Parallel()
	var none *model.ProjectLock
	if got := none.AgentOptIn(); !reflect.DeepEqual(got, model.LockAgents{}) {
		t.Errorf("no lock allows %+v, want nothing", got)
	}
	want := model.LockAgents{Folders: []string{".claude"}, Reviewer: "review",
		Hooks: []model.LockAgentHook{{Folder: ".claude", File: ".claude/settings.json"}}}
	if got := (&model.ProjectLock{Agents: want}).AgentOptIn(); !reflect.DeepEqual(got, want) {
		t.Errorf("the lock allows %+v, want %+v", got, want)
	}
}
