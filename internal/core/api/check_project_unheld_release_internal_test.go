package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestPlacedFilesHeldToNoReleaseSayWhatTheyLeaveUnjudged: a release that
// could not be opened ends the run not ready, with the rules and the step, and
// one that cannot be read for what it places leaves the exit and counts them.
// Planted failure: either row without its rules, or the second ending the run.
// Risk: a rule said to hold under a release nobody read.
func TestPlacedFilesHeldToNoReleaseSayWhatTheyLeaveUnjudged(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		closed bool
		kept   string
		tool   string
		ends   string
	}{
		"the copy not opened":   {true, ".gragas/presets/standin/a.conf", "standin", "; type gragas upgrade to hold the release at the pin; not judged: go.errors.9"},
		"the release not read":  {false, ".gragas/presets/standin/a.conf", "", "why; not judged: go.errors.9"},
		"no must rule of it":    {true, ".gragas/presets/other/a.conf", "", "why"},
		"nothing of any tool's": {true, ".gragas/presets/a.conf", "", "why"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := &placedCheck{l: project.Loaded{}, rulesOf: func(tool string) (int, []model.RuleID) {
				if tool == "standin" {
					return 1, []model.RuleID{"go.errors.9"}
				}
				return 0, nil
			}}
			check.notHeldToRelease(c.closed, []string{c.kept}, "why")
			rows := check.out.NotChecked
			if len(rows) != 1 || rows[0].Tool != c.tool || !strings.HasSuffix(rows[0].Msg, c.ends) ||
				slices.Contains(check.out.Unread, "go.errors.9") != strings.Contains(c.ends, "not judged") {
				t.Errorf("rows %+v, counted %v", rows, check.out.Unread)
			}
		})
	}
}
