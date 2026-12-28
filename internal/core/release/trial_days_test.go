package release_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// trialHistory is a history whose trial entries of go.errors.1, or of the ids
// given, hold the given times in their order; "-" is an entry with no time.
func trialHistory(t *testing.T, whens []string, ids ...string) ([]byte, []model.Digest) {
	t.Helper()
	es := baseEntries()
	for i := range whens {
		id := "go.errors.1"
		if i < len(ids) {
			id = ids[i]
		}
		es = append(es, entry{kind: "trial", entity: "rule:" + id, status: model.Trial, when: whens[i]})
	}
	return historyOf(t, es...)
}

// TestATrialIsPastItsWindowAfterItsReleasesAndThirtyDays: the trial finding
// takes both conditions, and the days run from the first trial entry of the
// rule that a release holds. Risk: releases made days apart end a trial before
// the rule was in use, or a time nobody can read ends the finding.
func TestATrialIsPastItsWindowAfterItsReleasesAndThirtyDays(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	day := 24 * time.Hour
	for name, c := range map[string]struct {
		whens    []string
		releases int
		noNow    bool
		branch   string // the time of an entry no release holds
		alias    bool
		found    bool
	}{
		"three releases in four days":   {whens: []string{ago(4 * day)}, releases: 3},
		"three releases and 31 days":    {whens: []string{ago(31 * day)}, releases: 3, found: true},
		"two releases and 31 days":      {whens: []string{ago(31 * day)}, releases: 2},
		"30 days to the second":         {whens: []string{ago(30 * day)}, releases: 3, found: true},
		"a second short of 30 days":     {whens: []string{ago(30*day - time.Second)}, releases: 3},
		"a time that cannot be read":    {whens: []string{"[hidden]"}, releases: 3, found: true},
		"a time in the future":          {whens: []string{ago(-day)}, releases: 3, found: true},
		"one time of two unread":        {whens: []string{ago(day), "yesterday"}, releases: 3, found: true},
		"no day given":                  {whens: []string{ago(day)}, releases: 3, noNow: true, found: true},
		"a later entry takes no day":    {whens: []string{ago(31 * day), ago(day)}, releases: 3, found: true},
		"a branch's older entry":        {whens: []string{ago(day)}, releases: 3, branch: ago(90 * day)},
		"a branch's later entry":        {whens: []string{ago(31 * day)}, releases: 3, branch: ago(day), found: true},
		"an alias's older entry counts": {whens: []string{ago(31 * day), ago(day)}, releases: 3, alias: true, found: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var ids []string
			r := model.Rule{ID: "go.errors.1", Status: model.Trial}
			if c.alias {
				ids, r.Aliases = []string{"go.errors.9"}, []model.RuleID{"go.errors.9"}
			}
			history, ds := trialHistory(t, c.whens, ids...)
			held := ds
			if c.branch != "" {
				history, _ = trialHistory(t, append(append([]string{}, c.whens...), c.branch))
			}
			in := cleanGate(t)
			in.History, in.BaseHistory = history, history
			in.Book.Rules = []model.Rule{r}
			in.Book.Identity.Governance.TrialReleases = 3
			in.Base.Identity.Governance.TrialReleases = 3
			if !c.noNow {
				in.Now = now
			}
			for i := range c.releases {
				in.Releases = append(in.Releases, release.Release{Name: "v1." + string(rune('1'+i)) + ".0", Entries: held})
			}
			var trial []string
			for _, f := range release.Gate(in) {
				if f.Kind == model.GateTrial {
					trial = append(trial, f.Msg)
				}
			}
			switch {
			case !c.found && len(trial) != 0:
				t.Errorf("findings %q, want none", trial)
			case c.found && (len(trial) != 1 || !strings.Contains(trial[0], "3 releases") || !strings.Contains(trial[0], "30 days")):
				t.Errorf("findings %q, want one naming the releases and the days", trial)
			}
		})
	}
}

// TestAnEntryWithNoTimeIsALineTheGateCannotRead: a trial entry with no time at
// all is no entry, so the trial is not judged by it and the gate does not pass.
func TestAnEntryWithNoTimeIsALineTheGateCannotRead(t *testing.T) {
	t.Parallel()
	history, ds := trialHistory(t, []string{"-"})
	in := cleanGate(t)
	in.History, in.BaseHistory = history, history
	in.Book.Rules = []model.Rule{{ID: "go.errors.1", Status: model.Trial}}
	in.Releases = []release.Release{{Name: "v1.1.0", Entries: ds}}
	if got := kindsOf(release.Gate(in)); !slices.Contains(got, model.GateUnreadable) {
		t.Errorf("kinds %v, want %v among them", got, model.GateUnreadable)
	}
}
