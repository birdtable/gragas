package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPlacedFilesHeldToNoReleaseSayWhatTheyLeaveUnjudged: a release the cache
// does not hold ends the run not ready, with the rules and the step, and every
// other cause, which that step does not end, leaves the exit and counts them.
// Planted failure: either row without its rules, or a fetch asked of a copy
// that fetching leaves as it is. Risk: a rule said to hold under a release
// nobody read.
func TestPlacedFilesHeldToNoReleaseSayWhatTheyLeaveUnjudged(t *testing.T) {
	t.Parallel()
	const step = "; type gragas fetch --apply to get the release the lock holds; not judged: go.errors.9"
	unfetched := fmt.Errorf("%w: the release: %w", ErrNotReady, port.ErrNotFetched)
	for name, c := range map[string]struct {
		err  error
		kept string
		tool string
		ends string
	}{
		"the copy not fetched":  {unfetched, ".gragas/presets/standin/a.conf", "standin", step},
		"the copy at fault":     {fmt.Errorf("%w: no rulebook at its root", ErrNotReady), ".gragas/presets/standin/a.conf", "", "why; not judged: go.errors.9"},
		"the release not read":  {errors.New("it places nothing readable"), ".gragas/presets/standin/a.conf", "", "why; not judged: go.errors.9"},
		"no must rule of it":    {unfetched, ".gragas/presets/other/a.conf", "", "why"},
		"nothing of any tool's": {unfetched, ".gragas/presets/a.conf", "", "why"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := &placedCheck{l: project.Loaded{}, rulesOf: func(tool string) (int, []model.RuleID) {
				if tool == "standin" {
					return 1, []model.RuleID{"go.errors.9"}
				}
				return 0, nil
			}}
			check.notHeldToRelease(c.err, []string{c.kept}, "why")
			rows := check.out.NotChecked
			if len(rows) != 1 || rows[0].Tool != c.tool || !strings.HasSuffix(rows[0].Msg, c.ends) ||
				slices.Contains(check.out.Unread, "go.errors.9") != strings.Contains(c.ends, "not judged") {
				t.Errorf("rows %+v, counted %v", rows, check.out.Unread)
			}
		})
	}
}

// TestARowCountsOnlyTheRulesNothingJudged: a rule the judgement of the configs
// found held, or found not to hold, is not counted beside a row the project
// cannot end, and one it could not compare is. Planted failure: every must rule
// of the tool counted. Risk: a rule that was judged and held left out of the
// held ones.
func TestARowCountsOnlyTheRulesNothingJudged(t *testing.T) {
	t.Parallel()
	check := &placedCheck{
		l: project.Loaded{Folder: "sub"},
		rulesOf: func(string) (int, []model.RuleID) {
			return 4, []model.RuleID{"held", "weaker", "uncompared", "unseen"}
		},
		judgedEntries: []audit.Judged{
			{Rule: "held", Tool: "standin"},
			{Rule: "weaker", Tool: "standin", Why: whyWeaker},
			{Rule: "uncompared", Tool: "standin", Why: whyUncompared},
			{Rule: "unseen", Tool: "other"},
		},
	}
	check.unshown("standin")
	rows := check.out.NotChecked
	if len(rows) != 1 || !strings.HasSuffix(rows[0].Msg, "; not judged: uncompared, unseen") ||
		!slices.Equal(check.out.Unread, []model.RuleID{"uncompared", "unseen"}) {
		t.Errorf("rows %+v, counted %v", rows, check.out.Unread)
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
	l.Pin.Version, l.Pin.Rulebook, l.Pin.Source = "1.0.0", "rules", "https://example.org/rules"
	l.Records.Lock = &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "rules", Version: "1.0.0", Fingerprint: "t2:" + strings.Repeat("a", 64)}}, Tools: []model.LockFile{{Path: placed}}}
	// the source serves releases, and the cache holds no copy of this one
	w.SeedRelease(l.Pin.Source, "v2.0.0", map[string]string{"rulebook.json": "{}\n"})
	got, err := placedChecks(t.Context(), w.Ports(), fstest.MapFS{placed: {}}, placedCheck{l: l, ask: ProjectAsk{Releases: Releases{Cache: "/cache"}}, rulesOf: func(string) (int, []model.RuleID) {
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
