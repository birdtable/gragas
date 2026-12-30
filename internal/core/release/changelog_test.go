package release_test

import (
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
		WasStatus: model.Proposed, Status: model.Trial, Tools: []string{"tsc"},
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

// A rule that comes to trial and drops a tool is not told how the dropped tool
// shows it.
func TestATrialRuleIsNotToldOfAToolItDropped(t *testing.T) {
	t.Parallel()
	d := release.Delta{Rules: []release.RuleDiff{{
		ID: "r1", Changes: []release.RuleChange{release.RuleStatus},
		WasStatus: model.Proposed, Status: model.Trial, Tools: []string{"eslint"},
		Bindings: []release.BindingDiff{{Entry: release.BoundEntry{Tool: "tsc", Target: "config", Key: "strict"}, Change: release.BindingRemoved}},
	}}}
	dropped := func(tool string) bool { return tool == "tsc" }
	for name, in := range map[string]release.ChangelogInputs{
		"no warning": {NoWarning: dropped},
		"no plugin":  {NoPlugin: dropped},
	} {
		in.Version, in.Date, in.Delta, in.Actions = "1.1.0", "2026-12-06", d, table()
		in.Bumped = release.Bumped{Version: "1.1.0", Level: release.LevelMinor}
		rel, err := release.Changelog(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := rel.Entries[0].ConsumerAction; got != "phrase of trial" {
			t.Errorf("%s: consumer action %q", name, got)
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
	if wordsDigest(t, proposed) == wordsDigest(t, written) {
		t.Fatal("a rewrite left the digest as it was")
	}
}

func wordsDigest(t *testing.T, r model.ChangelogRelease) string {
	t.Helper()
	d, err := release.WordsDigest(r)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestASentenceWithANewlineDoesNotShiftIntoTheNextEntry holds the digest to the words: two sets of
// words that a bare newline join would write the same bytes for have two digests.
func TestASentenceWithANewlineDoesNotShiftIntoTheNextEntry(t *testing.T) {
	t.Parallel()
	one := model.ChangelogRelease{Version: "1.0.1", Entries: []model.ChangelogEntry{
		{Entity: "r1", Change: model.ChangeChanged, Sentence: "a\nr2\nchanged\nb"},
	}}
	two := model.ChangelogRelease{Version: "1.0.1", Entries: []model.ChangelogEntry{
		{Entity: "r1", Change: model.ChangeChanged, Sentence: "a"},
		{Entity: "r2", Change: model.ChangeChanged, Sentence: "b"},
	}}
	if wordsDigest(t, one) == wordsDigest(t, two) {
		t.Fatal("a sentence with newlines shares a digest with two entries")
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

// TestACheckThatCantBeComparedIsNotCalledLooser: the changelog says which of
// the two a check is.
func TestACheckThatCantBeComparedIsNotCalledLooser(t *testing.T) {
	t.Parallel()
	for change, want := range map[release.BindingChange]string{
		release.BindingLoosened:      "A check is looser.",
		release.BindingCannotCompare: "A check changed, and gragas can't tell whether it is stricter or looser.",
	} {
		d := release.Delta{Rules: []release.RuleDiff{{
			ID: "r1", WasStatus: model.Trial, Status: model.Trial,
			Bindings: []release.BindingDiff{{Entry: release.BoundEntry{Tool: "tsc", Target: "config", Key: "strict"}, Change: change}},
		}}}
		rel, err := release.Changelog(release.ChangelogInputs{
			Version: "1.1.0", Date: "2026-12-28", Bumped: release.Bumped{Version: "1.1.0", Level: release.LevelMinor},
			Delta: d, Actions: table(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(rel.Entries) != 1 || rel.Entries[0].Sentence != want {
			t.Errorf("change %v: entries %+v, want the sentence %q", change, rel.Entries, want)
		}
	}
}

// TestANewTrialRuleSaysItsToolAndCountsAsBefore: an added rule on trial has
// no binding entry, so its own entry says what its tool does, and the number
// is that of any added rule.
func TestANewTrialRuleSaysItsToolAndCountsAsBefore(t *testing.T) {
	t.Parallel()
	d := release.Delta{Rules: []release.RuleDiff{{
		ID: "r1", Changes: []release.RuleChange{release.RuleAdded}, Status: model.Trial, Tools: []string{"tsc"},
	}}}
	bumped, err := release.Bump(d, "1.0.0")
	if err != nil || bumped.Version != "1.1.0" {
		t.Fatalf("an added rule makes %q, %v; want 1.1.0", bumped.Version, err)
	}
	for want, in := range map[string]release.ChangelogInputs{
		"phrase of trial_no_warning": {NoWarning: func(string) bool { return true }},
		"phrase of trial_unknown":    {NoPlugin: func(string) bool { return true }},
		"phrase of adopt":            {},
	} {
		in.Version, in.Bumped, in.Delta, in.Actions = "1.1.0", bumped, d, table()
		rel, err := release.Changelog(in)
		if err != nil || len(rel.Entries) != 1 || rel.Entries[0].ConsumerAction != want {
			t.Errorf("entries %v, %v; want one with %q", rel.Entries, err, want)
		}
	}
}

// TestAnAddedRuleThatDoesNotApplyAsksNothing: a proposed or retired rule that
// a release adds is listed as added, with no action for a project.
func TestAnAddedRuleThatDoesNotApplyAsksNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status   model.Status
		sentence string
	}{
		"proposed": {model.Proposed, "A new rule is proposed and does not apply yet."},
		"retired":  {model.Retired, "A rule is added as retired and does not apply."},
	} {
		rel, err := release.Changelog(release.ChangelogInputs{
			Version: "1.1.0", Bumped: release.Bumped{Version: "1.1.0", Level: release.LevelMinor}, Actions: table(),
			Delta: release.Delta{Rules: []release.RuleDiff{{ID: "r1", Changes: []release.RuleChange{release.RuleAdded}, Status: c.status}}},
		})
		if err != nil || len(rel.Entries) != 1 {
			t.Fatalf("%s: entries %v, %v; want one", name, rel.Entries, err)
		}
		if e := rel.Entries[0]; e.ConsumerAction != "phrase of none" || e.Sentence != c.sentence || e.Change != model.ChangeAdded {
			t.Errorf("%s: %s, %q, %q; want added, phrase of none, %q", name, e.Change, e.ConsumerAction, e.Sentence, c.sentence)
		}
	}
}

// A trial rule whose binding stands in an entry that a rule in force holds at
// error is built at that severity: the consumer action says it fails.
// Risk: the changelog calls a rule that ends a build a warning.
func TestATrialInAnEntryInForceFailsAsAnError(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, status model.Status, severity model.Severity, key string) model.Rule {
		return model.Rule{ID: id, Status: status, Bindings: []model.Binding{{Tool: "golangci-lint", Target: "config", Key: key, Severity: severity}}}
	}
	for name, c := range map[string]struct {
		held   model.Rule
		action string
	}{
		"held at error":   {bound("r2", model.Active, model.SeverityError, "depguard"), "trial_shared_entry"},
		"held at warning": {bound("r2", model.Active, model.SeverityWarning, "depguard"), "trial"},
		"held on trial":   {bound("r2", model.Trial, model.SeverityError, "depguard"), "trial"},
		"another entry":   {bound("r2", model.Active, model.SeverityError, "forbidigo"), "trial"},
	} {
		rel, err := release.Changelog(release.ChangelogInputs{
			Version: "1.1.0", Date: "2026-12-28", Bumped: release.Bumped{Version: "1.1.0", Level: release.LevelMinor},
			Actions: table(),
			Book:    model.Book{Rules: []model.Rule{bound("r1", model.Trial, model.SeverityError, "depguard"), c.held}},
			Delta: release.Delta{Rules: []release.RuleDiff{{
				ID: "r1", Changes: []release.RuleChange{release.RuleStatus},
				WasStatus: model.Proposed, Status: model.Trial,
				Bindings: []release.BindingDiff{{Entry: release.BoundEntry{Tool: "golangci-lint", Target: "config", Key: "depguard"}, Change: release.BindingAdded}},
			}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(rel.Entries) != 2 {
			t.Fatalf("%s: one entry for the status and one for the binding, got %d", name, len(rel.Entries))
		}
		status, binding := rel.Entries[0].ConsumerAction, rel.Entries[1].ConsumerAction
		if status != "phrase of "+c.action {
			t.Errorf("%s: the status's consumer action %q, want that of %s", name, status, c.action)
		}
		if (binding == "phrase of trial_shared_entry") != (c.action == "trial_shared_entry") {
			t.Errorf("%s: the binding's consumer action %q", name, binding)
		}
	}
}

// A trial rule whose entry comes into force has one line, a tightened one, that
// says it fails.
func TestASharedBindingSaysTheTrialRuleFails(t *testing.T) {
	t.Parallel()
	rel, err := release.Changelog(release.ChangelogInputs{
		Version: "1.1.0", Date: "2026-12-28", Bumped: release.Bumped{Version: "1.1.0", Level: release.LevelMinor},
		Actions: table(),
		Delta: release.Delta{Rules: []release.RuleDiff{{ID: "r1", Status: model.Trial, Bindings: []release.BindingDiff{{
			Entry:  release.BoundEntry{Tool: "golangci-lint", Target: "config", Key: "depguard"},
			Change: release.BindingTightened, Shared: true,
		}}}}},
	})
	if err != nil || len(rel.Entries) != 1 || rel.Entries[0].ConsumerAction != "phrase of trial_shared_entry" || rel.Entries[0].Change != model.ChangeTightened {
		t.Fatalf("entries %+v, %v", rel.Entries, err)
	}
}
