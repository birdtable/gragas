package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// changelogOf is a changelog of the releases versions, newest first, each with
// one entry: the rule go.<its place>.
func changelogOf(versions ...string) model.Changelog {
	c := model.Changelog{Rulebook: "acme"}
	for i, v := range versions {
		c.Releases = append(c.Releases, model.ChangelogRelease{Version: v, Entries: []model.ChangelogEntry{
			{Release: v, Entity: "go." + string(rune('a'+i)), Change: model.ChangeTightened, ConsumerAction: "check again"},
		}})
	}
	return c
}

// TestAnUpgradeNamesTheActionsOfEachReleaseAfterTheLocks: the entries of every
// release after the lock's are shown, those of a skipped one too, and none of
// the lock's own or an older one. Where the lock's release cannot be placed in
// the changelog for certain, or the one moved to is not its newest, every entry
// is shown under one line that says why: a release is not there, one is after
// the one moved to, a version is there twice, or one cannot be ordered. The one moved to is the changelog's first
// where a case names none. Risk: a plan that shows fewer actions than the move
// owes and does not say so.
func TestAnUpgradeNamesTheActionsOfEachReleaseAfterTheLocks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		from string
		to   string // "" for the changelog's first
		log  model.Changelog
		why  string // what the first line says, "" for none
		want []string
	}{
		"a skipped release's entry":            {from: "1.2.0", log: changelogOf("1.4.0", "1.3.0", "1.2.0", "1.1.0"), want: []string{"go.a", "go.b"}},
		"one release on":                       {from: "1.3.0", log: changelogOf("1.4.0", "1.3.0"), want: []string{"go.a"}},
		"ordered as versions, not as text":     {from: "1.9.0", log: changelogOf("1.10.0", "1.9.0", "1.2.0"), want: []string{"go.a"}},
		"a release newer than all is shown":    {from: "1.2.0", log: changelogOf("2.0.0", "1.3.0", "1.2.0"), want: []string{"go.a", "go.b"}},
		"nothing after the lock's":             {from: "1.3.0", log: changelogOf("1.3.0", "1.2.0")},
		"the lock's release is not there":      {from: "1.2.0", log: changelogOf("1.4.0", "1.1.0"), why: "it names no release 1.2.0, the one the lock holds", want: []string{"go.a", "go.b"}},
		"the lock's release is there twice":    {from: "1.2.0", log: changelogOf("1.4.0", "1.2.0", "1.2.0"), why: "it names release 1.2.0 twice", want: []string{"go.a", "go.b", "go.c"}},
		"another release is there twice":       {from: "1.2.0", log: changelogOf("1.4.0", "1.4.0", "1.2.0", "1.1.0"), why: "it names release 1.4.0 twice", want: []string{"go.a", "go.b", "go.c", "go.d"}},
		"a version that cannot be read":        {from: "1.2.0", log: changelogOf("1.4.0", "01.3.0", "1.2.0"), why: "it names a release 01.3.0, which is no version", want: []string{"go.a", "go.b", "go.c"}},
		"a version that would write a line":    {from: "1.2.0", log: changelogOf("1.4.0\nx", "1.2.0"), why: `it names a release 1.4.0\nx, which is no version`, want: []string{"go.a", "go.b"}},
		"the release moved to is not there":    {from: "1.2.0", to: "1.5.0", log: changelogOf("1.4.0", "1.2.0"), why: "it names no release 1.5.0, the one the upgrade moves to", want: []string{"go.a", "go.b"}},
		"a release after the one moved to":     {from: "1.2.0", to: "1.3.0", log: changelogOf("1.4.0", "1.3.0", "1.2.0"), why: "it names release 1.4.0, after 1.3.0, the one the upgrade moves to", want: []string{"go.a", "go.b", "go.c"}},
		"an empty changelog still says why":    {from: "1.2.0", why: "it names no release 1.2.0, the one the lock holds"},
		"a lock's version that cannot be read": {from: "v1", log: changelogOf("1.4.0", "1.3.0"), why: "it names no release v1, the one the lock holds", want: []string{"go.a", "go.b"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			to := c.to
			if to == "" && len(c.log.Releases) > 0 {
				to = c.log.Releases[0].Version
			}
			got := project.ActionLines(c.from, to, c.log, nil, asItIs)
			if c.why != "" {
				if want := "every entry of the changelog is shown: " + c.why; len(got) == 0 || got[0] != want {
					t.Fatalf("the lines are %q, want the first %q", got, want)
				}
				got = got[1:]
			}
			var named []string
			for _, line := range got {
				named = append(named, strings.SplitN(line, ":", 2)[0])
			}
			if !slices.Equal(named, c.want) {
				t.Errorf("the entries shown are %q, want %q", named, c.want)
			}
		})
	}
}

// TestAnActionsLineSaysWhatTheReleaseSaysOfIt: what changed, how and in which
// release, the sentence, what to do, and the remedy and link where there are
// any, each word escaped. Risk: a line of a plan the release wrote itself.
func TestAnActionsLineSaysWhatTheReleaseSaysOfIt(t *testing.T) {
	t.Parallel()
	log := model.Changelog{Releases: []model.ChangelogRelease{
		{Version: "1.4.0", Entries: []model.ChangelogEntry{
			{Entity: "go.old.2", Change: model.ChangeReplaced, ConsumerAction: "move to the new rule", Sentence: "A rule is replaced by another.", Remedy: "go.new.8", Diff: "https://example.com/d"},
			{Entity: "go.tight.5\nlock", Change: "tight\x1b[2K", ConsumerAction: "check\nagain", Sentence: "a\rb", Remedy: "c\nd", Diff: "e\nf"},
			{Entity: "go.bare.9", Change: model.ChangeAdded},
		}},
		{Version: "1.3.0"},
	}}
	want := []string{
		"go.old.2: replaced in 1.4.0; A rule is replaced by another.; to do: move to the new rule; remedy: go.new.8; diff: https://example.com/d",
		`go.tight.5\nlock: tight\x1b[2K in 1.4.0; a\rb; to do: check\nagain; remedy: c\nd; diff: e\nf`,
		"go.bare.9: added in 1.4.0",
	}
	if got := project.ActionLines("1.3.0", "1.4.0", log, nil, asItIs); !slices.Equal(got, want) {
		t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
