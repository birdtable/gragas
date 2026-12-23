package project_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// asItIs says a word as it is.
func asItIs(text string) string { return text }

// hides is a mask that has word for a listed name: a text that is the word, or
// holds it between two signs, is <name> whole, as a hashed name makes it. One
// behind an escape is not found, as the names list does not find it.
func hides(word string) func(string) string {
	return func(text string) string {
		at := strings.Index(text, word)
		if at < 0 {
			return text
		}
		if at > 0 && text[at-1] != '\n' && strings.ContainsAny(text[at-1:at], "abcdefghijklmnopqrstuvwxyz") {
			return text
		}
		return "<name>"
	}
}

// TestAnUpgradesSectionsAreSaidByTheirWords: with a mask, every section of an
// upgrade's plan has a shown form that says the same lines with each word
// masked where it stands, a path part by part and a release's word before it is
// escaped, while the plan and its delta are what they are with none.
//
// Risk: a word of a line is said past the mask, or the mask reaches the plan.
// Planted: each word in turn said as it is, a word escaped and then masked, the
// true lines made with the mask, and the shown form left out.
func TestAnUpgradesSectionsAreSaidByTheirWords(t *testing.T) {
	t.Parallel()
	const word = "zorbquux"
	rule := func(id string, status model.Status, by string, alias ...model.RuleID) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Strength: "must", ReplacedBy: model.RuleID(by), Aliases: alias}
	}
	waiver := func(id, of string) model.Waiver {
		return model.Waiver{ID: id, Rule: of, Path: "internal/" + word + "/a", State: "active"}
	}
	in := project.UpgradeInput{
		Rulebook: word, From: "1.2.0", To: "1.3.0", Chosen: "installed at x/" + word,
		ChosenSaid: func(say func(string) string) string { return "installed at " + project.SaidBy("/", "x/"+word, say) },
		Old: []model.Rule{
			rule(word+".gone.1", "active", ""), rule(word+".old.2", "active", ""), rule(word+".key.3", "active", ""), rule(word+".done.4", "active", ""),
		},
		New: []model.Rule{
			rule(word+".new.1", "active", ""), rule(word+".old.2", model.Retired, word+".new.1"),
			rule(word+".key.30", "active", "", word+".key.3"), rule(word+".done.4", model.Retired, ""),
		},
		OldCode: []project.CheckerCode{{Name: word + "-a", Publisher: "p", Digest: "d1"}, {Name: word + "-b", Publisher: word, Digest: "d1"}, {Name: "c", Publisher: word, Digest: "d1"}, {Name: "d", Publisher: word, Digest: "d1"}},
		NewCode: []project.CheckerCode{{Name: word + "-a", Publisher: word, Digest: "d1"}, {Name: "c", Publisher: word, Digest: "d2"}, {Name: "d", Publisher: word, Digest: "d1"}, {Name: word + "-e", Publisher: word, Digest: "d1"}},
		Waivers: []model.Waiver{waiver(word, word+".gone.1"), waiver("w-2", word+".old.2"), waiver("w-3", word+".key.3"), waiver("w-4", word+".done.4")},
		Changelog: &model.Changelog{Releases: []model.ChangelogRelease{
			{Version: "1.3.0", Entries: []model.ChangelogEntry{{
				Entity: "rule:" + word + ".new.1", Change: "added", Sentence: "\n" + word, ConsumerAction: "\n" + word, Remedy: "\n" + word, Diff: "\n" + word}}},
			{Version: "1.2.0"},
		}},
		Withdrawn: word + " is not withdrawn", Newer: "1.4.0",
		Pin:   &project.PinMove{File: ".gragas/" + word, From: "1.2.0", FromHash: "h1", Hash: "h2", By: project.BySource},
		Files: project.UpgradeFiles{Waivers: "a/" + word, State: "b/" + word, Lock: "c/" + word, History: "d/" + word},
		Own:   []model.Change{{Entity: "file:e/" + word, Field: "content", After: "\n" + word}},
	}
	placed, err := project.PlaceFiles(word, []project.PlaceFile{{Tool: word, Name: word, Data: []byte("x"), Own: "own/" + word}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	placed.Lines = append(placed.Lines, word+" said past the makers")
	in.Placed = placed
	delta, held := project.PlanUpgrade(in)
	for _, s := range held {
		if s.Shown != nil {
			t.Errorf("%q has a shown form with no mask", s.Title)
		}
	}
	in.Say = hides(word)
	under, got := project.PlanUpgrade(in)
	if !reflect.DeepEqual(under, delta) || len(got) != len(held) {
		t.Fatalf("the mask changes the plan: %+v, want %+v", under, delta)
	}
	want := map[string][]string{
		project.UpgradeChanges: {
			"the lock moves from release 1.2.0 to 1.3.0 of <name>: a minor release",
			"release 1.3.0 is the target: installed at x/<name>",
			".gragas/<name> moves from release 1.2.0 to 1.3.0, held to content_hash h2, which the source gives: the project holds no record of this release",
			"<name>",
			"the source lists release 1.4.0, newer than 1.3.0",
			"rule <name>: added",
			"rule <name>: replaced by <name>",
			"rule <name>: re-keyed as <name>",
			"rule <name>: active to retired",
			"rule <name>: gone from 1.3.0",
		},
		project.UpgradeActions: {"rule:<name>: added in 1.3.0; <name>; to do: <name>; remedy: <name>; diff: <name>"},
		project.UpgradeWritten: {
			"e/<name>: <name>",
			"a/<name>: 1 waiver re-keyed, and 3 redundant waivers kept and marked closed",
			"b/<name>: what the source withdraws, as read today",
			".gragas/<name>: release 1.3.0 and its content_hash",
			"1 placed file, each named below",
			"c/<name>: release 1.3.0, its commit, its fingerprint and the digest of each of its files",
			"d/<name>: one line for this yes",
		},
		project.UpgradeRekeyed: {
			"waiver <name> of <name> for internal/<name>/a: redundant, and closed: <name> is gone from 1.3.0",
			"waiver w-2 of <name> for internal/<name>/a: redundant, and closed: <name> is replaced by <name> in 1.3.0",
			"waiver w-3 of <name> for internal/<name>/a: re-keyed: <name> is <name> in 1.3.0",
			"waiver w-4 of <name> for internal/<name>/a: redundant, and closed: <name> is retired in 1.3.0",
		},
		project.UpgradePlaced: {
			"<name>/.gragas/presets/<name>/<name>: placed, for <name>, with own/<name> merged in",
			"<name>",
		},
		project.UpgradeCode: {
			"checker code <name>: publisher p to <name>, digest d1 to d1",
			"checker code c by <name>: digest d1 to d2",
			"checker code <name>: added, by <name>, digest d1",
			"checker code <name> by <name>: removed",
		},
	}
	for i, s := range got {
		if s.Title != held[i].Title || !slices.Equal(s.Lines, held[i].Lines) {
			t.Errorf("the mask changes %q:\n%s", s.Title, strings.Join(s.Lines, "\n"))
		}
		if s.Shown == nil || s.Shown.Title != s.Title || !slices.Equal(s.Shown.Lines, want[s.Title]) {
			t.Errorf("%q is shown as %+v\nwant\n%s", s.Title, s.Shown, strings.Join(want[s.Title], "\n"))
		}
	}
}

// TestAWordOverTwoPartsIsHidden: a path is masked part by part, and then whole
// for a name that goes over two of them. Risk: the parts pass one by one and the
// path says the name. Planted: the last pass left out.
func TestAWordOverTwoPartsIsHidden(t *testing.T) {
	t.Parallel()
	if got := project.SaidBy("/", "a/zorb/quux", hides("zorb/quux")); got != "<name>" {
		t.Errorf("got %q", got)
	}
	if got := project.SaidBy("/", "a/zorbquux/b", hides("zorbquux")); got != "a/<name>/b" {
		t.Errorf("got %q", got)
	}
}

// TestWhyEveryActionIsShownHidesAListedName: where a changelog's releases cannot
// be placed, the line that says why has each release it names masked before it
// is escaped, a version of another release beside it as it is.
//
// Risk: the one line of the section with a release's words that are no entry's
// says the name. Planted: each word in turn said as it is, and one escaped and
// then masked.
func TestWhyEveryActionIsShownHidesAListedName(t *testing.T) {
	t.Parallel()
	const word = "zorbquux"
	const named = "1.4.0-" + word
	for want, c := range map[string]struct {
		from, to string
		log      model.Changelog
	}{
		"it names a release <name>, which is no version":                     {"1.2.0", "1.4.0", changelogOf("1.4.0\n"+word, "1.2.0")},
		"it names release <name> twice":                                      {"1.2.0", named, changelogOf(named, named, "1.2.0")},
		"it names no release <name>, the one the lock holds":                 {named, "1.5.0", changelogOf("1.5.0", "1.2.0")},
		"it names no release <name>, the one the upgrade moves to":           {"1.2.0", named, changelogOf("1.3.0", "1.2.0")},
		"it names release <name>, after 1.3.0, the one the upgrade moves to": {"1.2.0", "1.3.0", changelogOf(named, "1.3.0", "1.2.0")},
		"it names release 1.5.0, after <name>, the one the upgrade moves to": {"1.2.0", named, changelogOf("1.5.0", named, "1.2.0")},
	} {
		got := project.ActionLines(c.from, c.to, c.log, hides(word))
		if want = "every entry of the changelog is shown: " + want; len(got) == 0 || got[0] != want {
			t.Errorf("the lines are %q, want the first %q", got, want)
		}
	}
}
