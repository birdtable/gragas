package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Risk: preset keeps a line, leaves the files for agents as they were and
// says nothing, so the next check calls them out of date.
func TestAKeptLineSaysToWriteTheAgentFilesAnew(t *testing.T) {
	t.Parallel()
	lock := model.LockRecord{Written: []model.WrittenFile{{Plugin: "claude"}, {Plugin: "claude"}}}
	added := []model.Skip{{Rule: "a"}}
	if got := staleAgents(lock, added); len(got) != 1 || got[0] != "the files for agents still name what you kept: type gragas init --agents claude --apply" {
		t.Errorf("said %q", got)
	}
	if got := append(staleAgents(lock, nil), staleAgents(model.LockRecord{}, added)...); len(got) != 0 {
		t.Errorf("nothing kept, or no harness: said %q", got)
	}
}
