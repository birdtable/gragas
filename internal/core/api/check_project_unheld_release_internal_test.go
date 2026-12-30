package coreapi

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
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
		"the copy not opened":   {true, ".gragas/presets/standin/a.conf", "standin", "; type gragas fetch --apply to get the release the lock holds; not judged: go.errors.9"},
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

// TestAReleaseNobodyHoldsEndsTheRunNotReady: a check that has no copy of the
// release and cannot open one names the tool's rules, ends not ready and says
// the step. Planted failure: the failed read taken for a held one. Risk: a
// machine without the release passes.
func TestAReleaseNobodyHoldsEndsTheRunNotReady(t *testing.T) {
	t.Parallel()
	const placed = ".gragas/presets/standin/a.conf"
	w := porttest.NewWorld(t)
	l := project.Loaded{Root: w.Seed("/proj", map[string]string{placed: "x\n"}), PinPath: ".gragas/pin.yaml"}
	l.Pin.Version, l.Pin.Rulebook = "1.0.0", "rules"
	l.Records.Lock = &model.LockRecord{Release: "rules", Version: "1.0.0", Tools: []model.LockFile{{Path: placed}}}
	got, err := placedChecks(t.Context(), w.Ports(), fstest.MapFS{placed: {}}, placedCheck{l: l, rulesOf: func(string) (int, []model.RuleID) {
		return 1, []model.RuleID{"go.errors.9"}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if rows := got.NotChecked; len(rows) != 1 || rows[0].Tool != "standin" || !strings.Contains(rows[0].Msg, "type gragas fetch --apply") ||
		!slices.Contains(got.Unread, "go.errors.9") {
		t.Errorf("rows %+v, counted %v", rows, got.Unread)
	}
}
