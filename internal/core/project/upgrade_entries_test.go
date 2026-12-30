package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// entriesOf is the changelog's release version with an entry for each of about.
func entriesOf(version string, about ...string) model.ChangelogRelease {
	r := model.ChangelogRelease{Version: version}
	for _, e := range about {
		r.Entries = append(r.Entries, model.ChangelogEntry{Release: version, Entity: e, Change: model.ChangeTightened})
	}
	return r
}

// TestThePlanCountsTheActionsOfTheRulesItDoesNotList: an entry of the changelog
// is left out only where it is about a rule the plan counts and does not list,
// by the rule's whole id, and the number left out is said with the file that has
// them all, none being no line.
// Risk: an action the project owes that the plan hides, or one hidden without a
// word.
func TestThePlanCountsTheActionsOfTheRulesItDoesNotList(t *testing.T) {
	t.Parallel()
	const (
		one = "1 action is for a rule that does not apply in this project, and is not listed; changelog.json of release 1.4.0 has them all"
		two = "2 actions are for rules that do not apply in this project, and are not listed; changelog.json of release 1.4.0 has them all"
	)
	rule := func(id string, strength model.Strength, kinds ...string) model.Rule {
		r := model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: strength}
		if len(kinds) > 0 {
			r.Scope = &model.RuleScope{Kinds: kinds}
		}
		return r
	}
	rekeyed := func(r model.Rule, was string) model.Rule { r.Aliases = []model.RuleID{model.RuleID(was)}; return r }
	golang, noKind := project.Scope{Parts: []string{"go"}, Kinds: []string{"cli"}}, project.Scope{Parts: []string{"go"}}
	was, is := []model.Rule{rule("web.a.1", model.Should)}, []model.Rule{rule("web.a.1", model.Must)}
	for name, c := range map[string]struct {
		old, now       []model.Rule
		before, after  []project.Scope // golang alone for none given
		log            []model.ChangelogRelease
		want           []string
		oldGone, newNo bool // the packages of that release are not known
	}{
		"one left out in both releases is counted": {old: was, now: is,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1", "go.a.1"), entriesOf("1.2.0", "web.a.1")}, want: []string{"go.a.1", one}},
		"one of each release moved over is counted": {old: was, now: is,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1"), entriesOf("1.3.0", "web.a.1"), entriesOf("1.2.0", "web.a.1")}, want: []string{two}},
		"one in scope in the release moved to is shown": {old: []model.Rule{rule("go.a.1", model.Should, "library")}, now: []model.Rule{rule("go.a.1", model.Must)},
			log: []model.ChangelogRelease{entriesOf("1.4.0", "go.a.1"), entriesOf("1.2.0")}, want: []string{"go.a.1"}},
		"one in scope in the release left is shown": {old: []model.Rule{rule("go.a.1", model.Should)}, now: []model.Rule{rule("go.a.1", model.Must, "library")},
			log: []model.ChangelogRelease{entriesOf("1.4.0", "go.a.1"), entriesOf("1.2.0")}, want: []string{"go.a.1"}},
		"one undecided in one release is shown": {old: []model.Rule{rule("go.a.1", model.Should, "library")}, now: []model.Rule{rule("go.a.1", model.Must, "library")},
			after: []project.Scope{noKind}, log: []model.ChangelogRelease{entriesOf("1.4.0", "go.a.1"), entriesOf("1.2.0")}, want: []string{"go.a.1"}},
		"all are shown where the old packages are not known": {old: was, now: is, oldGone: true,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1"), entriesOf("1.2.0")}, want: []string{"web.a.1"}},
		"all are shown where the new packages are not known": {old: was, now: is, newNo: true,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1"), entriesOf("1.2.0")}, want: []string{"web.a.1"}},
		"a word that is not the whole id is shown": {old: was, now: is,
			log:  []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1 ", "Web.a.1", "rule:web.a.1", "web.a.10"), entriesOf("1.2.0")},
			want: []string{"web.a.1 ", "Web.a.1", "rule:web.a.1", "web.a.10"}},
		"a binding, a preset entry and checker code are shown": {old: was, now: is,
			log:  []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1: lint a b", "preset: lint a b", "checker:web"), entriesOf("1.2.0")},
			want: []string{"web.a.1: lint a b", "preset: lint a b", "checker:web"}},
		"one replaced by a rule of this project is shown": {old: was,
			now: []model.Rule{{ID: "web.a.1", Status: model.Retired, Strength: model.Should, ReplacedBy: "go.a.1"}, rule("go.a.1", model.Must)},
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1", "go.a.1"), entriesOf("1.2.0")}, want: []string{"web.a.1", "go.a.1"}},
		"one that no rule line is for is shown": {old: was, now: was,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1"), entriesOf("1.2.0")}, want: []string{"web.a.1"}},
		"one that is gone is counted": {old: was, now: nil,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1"), entriesOf("1.2.0")}, want: []string{one}},
		"one re-keyed is counted by both its ids": {old: was, now: []model.Rule{rekeyed(rule("web.a.2", model.Should), "web.a.1")},
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.2"), entriesOf("1.3.0", "web.a.1"), entriesOf("1.2.0")}, want: []string{two}},
		"an id that another rule has taken is that rule's": {old: []model.Rule{rule("go.a.1", model.Should, "library")},
			now: []model.Rule{rekeyed(rule("go.a.2", model.Should, "library"), "go.a.1"), rule("go.a.1", model.Should)},
			log: []model.ChangelogRelease{entriesOf("1.4.0", "go.a.1"), entriesOf("1.2.0")}, want: []string{"go.a.1"}},
		"all are shown where the lock's release is not in it": {old: was, now: is,
			log: []model.ChangelogRelease{entriesOf("1.4.0", "web.a.1")}, want: []string{"every entry of the changelog is shown", "web.a.1"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.4.0", Old: c.old, New: c.now,
				OldScopes: []project.Scope{golang}, NewScopes: []project.Scope{golang}, Changelog: &model.Changelog{Releases: c.log}}
			if c.before != nil {
				in.OldScopes = c.before
			}
			if c.after != nil {
				in.NewScopes = c.after
			}
			if c.oldGone {
				in.OldScopes = nil
			}
			if c.newNo {
				in.NewScopes = nil
			}
			_, secs := project.PlanUpgrade(in)
			var got []string
			for _, l := range sectionOf(t, secs, project.UpgradeActions) {
				about, _, _ := strings.Cut(l, ": tightened in ")
				about, _, _ = strings.Cut(about, ": it names no release")
				got = append(got, about)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the consumer actions are for\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

// TestAMaskedEntryIsCountedAsItIs: which entries are left out is chosen on the
// changelog as it is held, so the shown plan has the same lines, with the
// release its last line names masked.
// Risk: a name hidden on a screen that changes which actions a person is told of.
func TestAMaskedEntryIsCountedAsItIs(t *testing.T) {
	t.Parallel()
	golang := []project.Scope{{Parts: []string{"go"}}}
	in := project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0", OldScopes: golang, NewScopes: golang,
		New:       []model.Rule{{ID: "go.a.1", Status: model.Active}, {ID: "web.a.1", Status: model.Active}},
		Changelog: &model.Changelog{Releases: []model.ChangelogRelease{entriesOf("1.3.0", "go.a.1", "web.a.1"), entriesOf("1.2.0")}},
		Say:       func(string) string { return "<name>" }}
	_, secs := project.PlanUpgrade(in)
	at := slices.IndexFunc(secs, func(s model.Section) bool { return s.Title == project.UpgradeActions })
	if at < 0 || secs[at].Shown == nil {
		t.Fatal("the plan's consumer actions have no shown form")
	}
	const counted = "1 action is for a rule that does not apply in this project, and is not listed; changelog.json of release "
	if held, want := secs[at].Lines, []string{"go.a.1: tightened in 1.3.0", counted + "1.3.0 has them all"}; !slices.Equal(held, want) {
		t.Errorf("held =\n%s\nwant\n%s", strings.Join(held, "\n"), strings.Join(want, "\n"))
	}
	if shown, want := secs[at].Shown.Lines, []string{"<name>: <name> in <name>", counted + "<name> has them all"}; !slices.Equal(shown, want) {
		t.Errorf("shown =\n%s\nwant\n%s", strings.Join(shown, "\n"), strings.Join(want, "\n"))
	}
}
