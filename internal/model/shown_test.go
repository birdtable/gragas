package model_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// marked is in every text of markedBook.
const marked = "zzqx"

// markedBook is a book with the mark in every text of its one rule, and in
// every value of a binding but the last.
func markedBook(id model.RuleID, private bool) model.Book {
	say := func(s string) string { return marked + " " + s }
	return model.Book{
		Identity: model.RulebookIdentity{Name: "house", Private: private},
		Rules: []model.Rule{{
			ID: id, Statement: say("statement"),
			Reasoning:  &model.Reasoning{Definition: say("definition"), Pros: []string{say("pro")}, Cons: []string{say("con")}},
			Exemptions: []model.Exemption{{Reason: say("exempt")}},
			Sources:    []model.Citation{{Ref: "s", Where: say("where"), Says: say("says")}},
			Replaces:   &model.Replaces{Rule: "a.b.9", Reason: say("replaces")},
			Bindings: []model.Binding{
				{Tool: "value", Value: say("message")},
				{Tool: "option", Options: map[string]any{"deny": []any{map[string]any{"desc": say("desc")}}}},
				{Tool: "key", Options: map[string]any{say("key"): true}},
				{Tool: "fill", Fills: []any{marked + `\d`}},
				{Tool: "address", Value: "https://" + marked},
				{Tool: "kept", Value: "internal/**/*.go", Options: map[string]any{"max": 3}, Remedy: say("remedy"), Reason: say("reason"), Misses: say("misses"), NoTool: say("no_tool")},
			},
		}},
		Anchors:   map[model.RuleID]string{id: marked},
		Terms:     []model.Term{{Slug: "t", Definition: say("term"), Literal: say("literal")}},
		Sources:   []model.Source{{Slug: "s", Title: say("title"), Locator: say("locator"), Attribution: say("by")}},
		Decisions: []model.Decision{{Slug: "d", Title: say("title"), Text: say("text"), Rejected: []string{say("rejected")}, Who: say("who")}},
		RuleMaps:  []model.RuleMapDecl{{Rows: []model.RuleMapRow{{Left: id, Reason: say("map")}}}},
		History:   []model.HistoryEntry{{Reason: say("history")}},
	}
}

// TestShownHoldsBackEveryTextOfAPrivateBook: a project not marked private gets
// no text of a private rulebook, by number alone, and the settings that are
// names; a marked project and a public rulebook get all of it, and the whole
// book is not changed by the showing.
// Risk: a field or a value's depth keeps a text.
func TestShownHoldsBackEveryTextOfAPrivateBook(t *testing.T) {
	t.Parallel()
	whole := model.Whole(markedBook("a.b.1", true))
	got := whole.Shown(false)
	if text := fmt.Sprintf("%+v %+v", got.Book, got.Rules[0].Reasoning) + fmt.Sprintf("%+v", got.Rules[0].Replaces); strings.Contains(text, marked+" ") || strings.Contains(text, "://") {
		t.Errorf("shown holds a text: %s", text)
	}
	if !got.Held["a.b.1"] || !got.Unchecked["a.b.1"] || len(got.Rules[0].Bindings) != 1 || got.Rules[0].Bindings[0].Tool != "kept" || got.Rules[0].Bindings[0].NoTool != model.HeldText {
		t.Errorf("shown held %v, unchecked %v, bindings %+v; want the one binding of names, its no_tool said held", got.Held, got.Unchecked, got.Rules[0].Bindings)
	}
	for name, b := range map[string]model.ShownBook{
		"a marked project":  whole.Shown(true),
		"a public rulebook": model.Whole(markedBook("a.b.1", false)).Shown(false),
	} {
		if len(b.Held) != 0 || b.Rules[0].Statement != marked+" statement" || len(b.Rules[0].Bindings) != 6 || b.Terms[0].Definition != marked+" term" {
			t.Errorf("%s was not shown the whole book: %+v", name, b.Rules[0])
		}
	}
	if u := whole.Unshown(); u.Rules[0].Statement == "" || u.Rules[0].Reasoning == nil || u.Rules[0].Exemptions[0].Reason == "" ||
		u.Rules[0].Sources[0].Says == "" || u.Terms[0].Definition == "" || u.RuleMaps[0].Rows[0].Reason == "" || u.History[0].Reason == "" {
		t.Errorf("showing changed the whole book: %+v", u)
	}
}

// TestASettingThatHoldsATextIsNotShown: a value with no blank that is one of
// the rule's own texts, or holds one, is left out as a sentence is.
// Risk: a one-word message is written into a tool's config.
func TestASettingThatHoldsATextIsNotShown(t *testing.T) {
	t.Parallel()
	for value, shown := range map[string]bool{"Forbidden": false, "isForbidden.go": false, "allowed.go": true} {
		b := model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{{ID: "a.b.1", Statement: "Forbidden", Bindings: []model.Binding{{Value: value}}}}}
		if got := model.Whole(b).Shown(false); (len(got.Rules[0].Bindings) == 1) != shown {
			t.Errorf("the value %q: bindings %+v, want shown %t", value, got.Rules[0].Bindings, shown)
		}
	}
}

// TestARuleSharedWithAPublicBookKeepsItsText: in a join, what a public book
// holds too is shown, and what the private one alone holds is not.
// Risk: a public rulebook loses its texts beside a private one, or a private
// rule written under a new id is shown.
func TestARuleSharedWithAPublicBookKeepsItsText(t *testing.T) {
	t.Parallel()
	public, private := markedBook("a.b.1", false), markedBook("a.b.1", true)
	private.Rules = append(private.Rules, model.Rule{ID: "a.b.2", Statement: marked + " own"})
	join := func(books []model.Book) (model.Book, []map[model.RuleID]model.RuleID, error) {
		out := books[0]
		own := books[1].Rules[1]
		own.ID = "other:a.b.2"
		out.Rules = append(out.Rules[:1:1], own)
		return out, []map[model.RuleID]model.RuleID{{"a.b.1": "a.b.1"}, {"a.b.1": "a.b.1", "a.b.2": "other:a.b.2"}}, nil
	}
	whole, _, err := model.JoinWhole([]model.WholeBook{model.Whole(public), model.Whole(private)}, []string{"", "other:"}, join)
	if err != nil {
		t.Fatal(err)
	}
	got := whole.Shown(false)
	if got.Rules[0].Statement != marked+" statement" || got.Rules[1].Statement != "" || got.Held["a.b.1"] || !got.Held["other:a.b.2"] {
		t.Errorf("shown %q and %q, held %v", got.Rules[0].Statement, got.Rules[1].Statement, got.Held)
	}
	if got.Sources[0].Title == "" || got.Terms[0].Definition == "" {
		t.Errorf("an entry the public book holds lost its text: %+v %+v", got.Sources[0], got.Terms[0])
	}
}

// Planted failure: a value judged by its outer kind only, or by its values and
// not its keys.
func TestASettingIsShownOnlyWhereEveryStringInItIsAName(t *testing.T) {
	t.Parallel()
	const sentence = "never call it"
	for name, row := range map[string]struct {
		options map[string]any
		shown   bool
	}{
		"names at depth":        {map[string]any{"deny": []any{map[string]any{"pkg": "os/exec", "n": int64(2), "on": true, "no": nil}}}, true},
		"a sentence at depth":   {map[string]any{"deny": []any{map[string]any{"why": sentence}}}, false},
		"a sentence as a key":   {map[string]any{"deny": []any{map[string]any{sentence: true}}}, false},
		"an address at depth":   {map[string]any{"see": []string{"https://example.test"}}, false},
		"a kind not known here": {map[string]any{"deny": []int{1}}, false},
	} {
		b := model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{{Options: row.options}}}}}
		got := model.Whole(b).Shown(false)
		if (len(got.Rules[0].Bindings) == 1) != row.shown || got.Unchecked["a.b.1"] == row.shown {
			t.Errorf("%s: bindings %+v, unchecked %v, want shown %t", name, got.Rules[0].Bindings, got.Unchecked, row.shown)
		}
	}
}

// Planted failure: a private rule keeps the binding that runs its rulebook's
// own checker code.
func TestARuleOfAPrivateBooksCheckerCodeIsNotChecked(t *testing.T) {
	t.Parallel()
	b := markedBook("a.b.1", true)
	b.Rules[0].Bindings = []model.Binding{{Tool: "standin", Key: "k", Checker: "own"}}
	got := model.Whole(b).Shown(false)
	if len(got.Rules[0].Bindings) != 0 || !got.Unchecked["a.b.1"] {
		t.Errorf("bindings %v, unchecked %v; want none and a.b.1", got.Rules[0].Bindings, got.Unchecked)
	}
	if kept := model.Whole(b).Shown(true); len(kept.Rules[0].Bindings) != 1 {
		t.Errorf("a marked project has bindings %v", kept.Rules[0].Bindings)
	}
}

// TestAPrivateRulesReviewQuestionIsNotShown: at the last rung a binding's key
// is a sentence of the rulebook, so it is said held and the binding stays; a
// sentence as a key at another rung leaves the binding out. What a ban's one
// place is goes too.
// Risk: explain names the review question of a private rule.
func TestAPrivateRulesReviewQuestionIsNotShown(t *testing.T) {
	t.Parallel()
	asked := func(key string) model.Binding {
		return model.Binding{Tool: "review", Target: model.TargetSource, Rung: model.MaxRung, Key: key,
			NoTool: marked + " no tool", Owner: &model.BindingOwner{What: marked + " the one file", Place: model.PlaceFile}}
	}
	whole := model.Whole(model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{
		asked("Forbidden"), asked(marked + " and this?"),
		{Tool: "sentence", Rung: 2, Key: marked + " a sentence"},
		{Tool: "kept", Rung: 2, Key: "no-console"},
		{Tool: "quoted", Rung: 2, Value: "Forbidden"},
	}}}})
	got := whole.Shown(false)
	var said []string
	for _, b := range got.Rules[0].Bindings {
		line := b.Tool + "|" + b.Key
		if b.Owner != nil {
			line += fmt.Sprintf("|%s|%+v", b.NoTool, *b.Owner)
		}
		said = append(said, line)
	}
	question := fmt.Sprintf("review|%s|%s|{What: Place:file Per:}", model.HeldText, model.HeldText)
	if want := []string{question, question, "kept|no-console"}; !slices.Equal(said, want) || !got.Unchecked["a.b.1"] {
		t.Errorf("shown %q, unchecked %v; want %q and unchecked", said, got.Unchecked, want)
	}
	all := whole.Shown(true).Rules[0].Bindings
	if len(all) != 5 || all[0].Key != "Forbidden" || all[0].Owner.What != marked+" the one file" || whole.Unshown().Rules[0].Bindings[0].Owner.What == "" {
		t.Errorf("a marked project was not shown the whole bindings: %+v", all)
	}
}

// Planted failure: a citation's place is a tool's rule name, and a binding of
// that name is left out for it.
func TestACitationPlaceThatIsANameLeavesNoBindingOut(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "a.b.1", Statement: "one statement",
		Sources:  []model.Citation{{Where: "wrapcheck"}},
		Bindings: []model.Binding{{Tool: "t", Rung: 2, Key: "wrapcheck"}}}
	got := model.Whole(model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{rule}}).Shown(false)
	if len(got.Rules) != 1 || len(got.Rules[0].Bindings) != 1 || len(got.Unchecked) != 0 {
		t.Errorf("the binding was left out: %+v, unchecked %v", got.Rules, got.Unchecked)
	}
	if slices.Contains(got.Texts["a.b.1"], "wrapcheck") {
		t.Errorf("a name is counted as a text: %q", got.Texts["a.b.1"])
	}
}

// Planted failure: a file holds only the value of a setting that was left out,
// a reason for replacing a rule or a citation's place, and check looks for none.
func TestTheTextsOfAHeldRuleNameWhatWasLeftOut(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "a.b.1", Statement: "one statement",
		Replaces: &model.Replaces{Rule: "a.b.0", Reason: "why it was replaced"},
		Sources:  []model.Citation{{Where: "the second chapter"}},
		Bindings: []model.Binding{{Tool: "t", Rung: 2, Key: "k",
			Value:   []any{"a value of words", "PlainOne"},
			Options: map[string]any{"a key of words": map[string]any{"x": "an option of words"}},
			Fills:   []string{"a fill of words"}}}}
	got := model.Whole(model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{rule}}).Shown(false).Texts["a.b.1"]
	for _, want := range []string{"why it was replaced", "the second chapter", "a value of words", "a key of words", "an option of words", "a fill of words"} {
		if !slices.Contains(got, want) {
			t.Errorf("the texts lack %q: %q", want, got)
		}
	}
	if slices.Contains(got, "PlainOne") || slices.Contains(got, "x") {
		t.Errorf("a name is counted as a text: %q", got)
	}
}

// An allow's reason is the rulebook's own words, wherever the allow stands:
// the rulebook's identity, a base's row or a lock.
func TestAPrivateRulebooksAllowReasonsAreNotShown(t *testing.T) {
	t.Parallel()
	allow := func() []model.Allow { return []model.Allow{{Rule: "go.errors.1", Reason: "ZQXMARK"}} }
	book := model.Book{
		Identity: model.RulebookIdentity{Private: true, Allow: allow(), Bases: []model.Base{{Allow: allow()}}},
		Locks:    []model.BookLock{{Allow: allow()}},
	}
	got := model.Whole(book).Shown(false)
	for where, lines := range map[string][]model.Allow{"identity": got.Identity.Allow, "base": got.Identity.Bases[0].Allow, "lock": got.Locks[0].Allow} {
		if lines[0].Reason != model.HeldText {
			t.Errorf("the %s's allow says %q", where, lines[0].Reason)
		}
	}
	public := model.Whole(model.Book{})
	joined, _, err := model.JoinWhole([]model.WholeBook{public, model.Whole(book)}, []string{"", ""}, func([]model.Book) (model.Book, []map[model.RuleID]model.RuleID, error) {
		return book, nil, nil
	})
	if err != nil || joined.Shown(false).Locks[0].Allow[0].Reason != model.HeldText {
		t.Errorf("a join's lock says %q, %v", joined.Shown(false).Locks[0].Allow[0].Reason, err)
	}
	if book.Identity.Allow[0].Reason != "ZQXMARK" || book.Identity.Bases[0].Allow[0].Reason != "ZQXMARK" || book.Locks[0].Allow[0].Reason != "ZQXMARK" {
		t.Error("showing the rulebook changed the rulebook")
	}
}
