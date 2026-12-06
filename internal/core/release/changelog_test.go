package release_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

func table() release.ActionTable {
	t := release.ActionTable{}
	for _, a := range release.Actions() {
		t[a] = "phrase of " + string(a)
	}
	return t
}

func TestTheActionTableIsClosed(t *testing.T) {
	t.Parallel()
	good := func() map[string]string {
		m := map[string]string{}
		for _, a := range release.Actions() {
			m[string(a)] = "a"
		}
		return m
	}
	if _, err := release.NewActions(good()); err != nil {
		t.Fatalf("a table of every action: %v", err)
	}
	for name, edit := range map[string]func(map[string]string){
		"an unknown key":  func(m map[string]string) { m["nothing"] = "a" },
		"a missing key":   func(m map[string]string) { delete(m, "none") },
		"an empty phrase": func(m map[string]string) { m["none"] = "" },
		"two lines":       func(m map[string]string) { m["none"] = "a\nb" },
	} {
		m := good()
		edit(m)
		if _, err := release.NewActions(m); err == nil {
			t.Errorf("%s: the table was read", name)
		}
	}
}

func TestATrialOnAToolWithNoWarningFailsAsAnError(t *testing.T) {
	t.Parallel()
	d := release.Delta{Rules: []release.RuleDiff{{
		ID: "r1", Changes: []release.RuleChange{release.RuleStatus},
		WasStatus: model.Proposed, Status: model.Trial,
		Bindings: []release.BindingDiff{{Entry: release.BoundEntry{Tool: "tsc", Target: "config", Key: "strict"}, Change: release.BindingAdded}},
	}}}
	rel, err := release.Changelog(release.ChangelogInputs{
		Version: "1.1.0", Date: "2026-12-06", Bumped: release.Bumped{Version: "1.1.0", Level: release.LevelMinor},
		Delta: d, Actions: table(), NoWarning: func(tool string) bool { return tool == "tsc" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rel.Entries) != 2 {
		t.Fatalf("one entry for the status and one for the binding, got %d", len(rel.Entries))
	}
	for _, e := range rel.Entries {
		if e.ConsumerAction != "phrase of trial_no_warning" {
			t.Errorf("%s: consumer action %q", e.Entity, e.ConsumerAction)
		}
	}
}

func TestAFirstReleaseReadsFirstRelease(t *testing.T) {
	t.Parallel()
	rel, err := release.Changelog(release.ChangelogInputs{
		Version: "1.0.0", Bumped: release.Bumped{Version: "1.0.0", First: true}, Actions: table(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rel.Note != release.FirstReleaseChangelog || len(rel.Entries) != 0 || rel.Bump != "" {
		t.Fatalf("got %+v", rel)
	}
}

func TestAPersonsWordsReplaceTheProposalAndMoveTheDigest(t *testing.T) {
	t.Parallel()
	in := release.ChangelogInputs{
		Version: "1.0.1", Bumped: release.Bumped{Version: "1.0.1", Level: release.LevelPatch}, Actions: table(),
		Delta: release.Delta{Rules: []release.RuleDiff{{ID: "r1", Changes: []release.RuleChange{release.RuleExplanation}}}},
	}
	proposed, err := release.Changelog(in)
	if err != nil {
		t.Fatal(err)
	}
	in.Words = release.Words{Note: "Wording only.", Sentences: map[string]string{"r1\nchanged": "We reworded one rule."}}
	written, err := release.Changelog(in)
	if err != nil {
		t.Fatal(err)
	}
	if written.Note != "Wording only." || written.Entries[0].Sentence != "We reworded one rule." {
		t.Fatalf("the words were not taken: %+v", written)
	}
	if release.WordsDigest(proposed) == release.WordsDigest(written) {
		t.Fatal("a rewrite left the digest as it was")
	}
}

func TestAChangedCheckerIsItsOwnAction(t *testing.T) {
	t.Parallel()
	rel, err := release.Changelog(release.ChangelogInputs{
		Version: "1.0.1", Bumped: release.Bumped{Version: "1.0.1", Level: release.LevelPatch}, Actions: table(),
		Was: []model.CheckerRecord{{Name: "c", Digest: "sha256:a"}},
		Now: []model.CheckerRecord{{Name: "c", Digest: "sha256:b"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rel.Entries) != 1 || rel.Entries[0].ConsumerAction != "phrase of checker_code" {
		t.Fatalf("got %+v", rel.Entries)
	}
}
