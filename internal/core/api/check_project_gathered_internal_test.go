package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleAnotherBindingJudgedIsNotUnjudged checks what counts as judged beside a recorded binding. Risk: a rule a key
// of gragas's own or the tier contract judged is red, or one whose config was left out is missing from the finding.
func TestARuleAnotherBindingJudgedIsNotUnjudged(t *testing.T) {
	t.Parallel()
	tiers := model.Binding{Tool: audit.Program, Key: audit.KeyTiers}
	other := model.Binding{Tool: "golangci-lint", Key: "linters.errcheck"}
	for name, c := range map[string]struct {
		bind   model.Binding
		judged []audit.Judged
		held   bool
		want   bool
	}{
		"the tier contract judged":   {bind: tiers, held: true, want: true},
		"the tier contract did not":  {bind: tiers},
		"a config compared":          {bind: other, judged: []audit.Judged{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}}, want: true},
		"compared and not held":      {bind: other, judged: []audit.Judged{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key, Why: whyWeaker}}, want: true},
		"a config left out":          {bind: other, judged: leftOut(other.Tool, []audit.Binding{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}})},
		"a binding no read spoke of": {bind: other, judged: unspoken([]audit.Binding{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}}, nil)},
		"no read at all":             {bind: other},
	} {
		book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{c.bind}}}}
		from := holdsFrom{book: book, judged: c.judged, contract: func(string) bool { return c.held }}
		if got := judgedElsewhere(from)("a.b.1"); got != c.want {
			t.Errorf("%s: judged %v, want %v", name, got, c.want)
		}
	}
}

// TestAMustRuleThatWaitsForAPlaceIsNotJudged checks a rule whose binding waits for a place the pin does not name.
// Risk: the rule is checked nowhere and the check ends done.
func TestAMustRuleThatWaitsForAPlaceIsNotJudged(t *testing.T) {
	t.Parallel()
	bd := model.Binding{Tool: "standin", Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["a"]`}}},
		Rules:      []model.Rule{{ID: "a.b.1", Status: model.Active, Strength: model.Must, Bindings: []model.Binding{bd}}, {ID: "a.b.2", Bindings: []model.Binding{{ShownBy: []model.ShownMark{{Path: "x"}}}}}},
	}
	look := waitingLook{known: true, look: func() markLook { return markLook{} }}
	inPlay := []audit.Binding{{Rule: "a.b.1", Tool: "standin", Key: "k"}}
	waits := map[waitingBinding]bool{{"a.b.1", "standin", "k"}: true}
	for name, c := range map[string]struct {
		waits     map[waitingBinding]bool
		elsewhere bool
		held      []model.HeldRow
		waived    bool
		want      int
	}{
		"it waits":               {waits: waits, want: 1},
		"nothing waits":          {},
		"another binding judged": {waits: waits, elsewhere: true},
		"a check of the project": {waits: waits, held: []model.HeldRow{{Rule: "a.b.1"}}},
		"a waiver stands for it": {waits: waits, waived: true},
	} {
		clears := map[model.RuleID]string{}
		if c.waived {
			clears["a.b.1"] = "a waiver"
		}
		got, exempt, _ := unplacedRules(book, inPlay, pluginTools{waits: c.waits}, model.ProjectCheck{ProjectChecks: c.held},
			heldOff{func(model.RuleID) bool { return c.elsewhere }, noRow, clears, nil}, look)
		if (len(exempt) == 1) != c.waived {
			t.Errorf("%s: exempt %q", name, exempt)
		}
		if len(got) != c.want || c.want == 1 && (got[0].missing != "waits for views" || got[0].add != "name views in the pin's places, or add a skip of the rule for the whole project") {
			t.Errorf("%s: %+v, want %d", name, got, c.want)
		}
	}
}

// TestARuleTwoToolsHoldNamesBothSteps: each tool is asked for its own step, so
// the finding names both and counts the rule once.
//
// Risk: the second step shows only after the first is added.
func TestARuleTwoToolsHoldNamesBothSteps(t *testing.T) {
	t.Parallel()
	out := notJudgedByAny(model.ProjectCheck{}, []unjudgedRule{
		{"a.b.1", "no CI step runs one", "a step that runs one"},
		{"a.b.1", "no CI step runs two", "a step that runs two"},
		{"a.b.1", "no CI step runs two", "a step that runs two"},
	})
	if len(out.Findings) != 1 {
		t.Fatalf("want one finding: %+v", out.Findings)
	}
	f := out.Findings[0]
	const msg = "1 must rule is not judged: a.b.1: no CI step runs one and no CI step runs two"
	const fix = "all of these: a step that runs one and a step that runs two"
	if f.Msg != msg || f.Fix != fix || f.Counts != 1 || f.Rule != "a.b.1" {
		t.Errorf("finding = %+v", f)
	}
}

// TestOnlyARowOrSkipOfTheWholeProjectClearsARule: one for a folder or a file
// leaves the rule in the finding.
//
// Risk: a row for one folder turns a rule off everywhere, unsaid.
func TestOnlyARowOrSkipOfTheWholeProjectClearsARule(t *testing.T) {
	t.Parallel()
	const today = "2026-12-24"
	book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Status: model.Active, Strength: model.Must}}}
	inPlay := []audit.Binding{{Rule: "a.b.1", Tool: "standin"}}
	for name, c := range map[string]struct {
		row     string
		skips   []model.Skip
		skipped bool
		cleared bool
	}{
		"a row with no path":        {row: `{"rule":"a.b.1","expires":"2099-01-01"}`, cleared: true},
		"a row of the root":         {row: `{"rule":"a.b.1","path":".","expires":"2099-01-01"}`, cleared: true},
		"a row of the root slashed": {row: `{"rule":"a.b.1","path":"./","expires":"2099-01-01"}`, cleared: true},
		"a row with a list":         {row: `{"rule":"a.b.1","path":["tools"],"expires":"2099-01-01"}`},
		"a row with a number":       {row: `{"rule":"a.b.1","path":1,"expires":"2099-01-01"}`},
		"a row with a null":         {row: `{"rule":"a.b.1","path":null,"expires":"2099-01-01"}`},
		"a row with an empty path":  {row: `{"rule":"a.b.1","path":"","expires":"2099-01-01"}`},
		"a row with a slash":        {row: `{"rule":"a.b.1","path":"/","expires":"2099-01-01"}`},
		"a row of a folder":         {row: `{"rule":"a.b.1","path":"tools","expires":"2099-01-01"}`},
		"a row that has expired":    {row: `{"rule":"a.b.1","expires":"2026-01-01"}`},
		"a skip of everything":      {skips: []model.Skip{skipAt("a.b.1", ".", "2099-01-01")}, skipped: true},
		"a skip in a folder":        {skips: []model.Skip{skipAt("a.b.1", "tools", "2099-01-01")}},
		"a skip that has ended":     {skips: []model.Skip{skipAt("a.b.1", ".", "2026-01-01")}},
	} {
		repo := fstest.MapFS{project.ExemptionsFile: {Data: []byte(`{"exemptions":[` + c.row + `]}`)}}
		clears := wholeClears(repo, today)
		_, said := cleared(nil, "a.b.1", clears)
		if said != c.cleared {
			t.Errorf("%s: cleared %v, want %v", name, said, c.cleared)
		}
		rows, exempt := unheldRules(book, inPlay, "no build", orSkipped(noRow, c.skips, today), clears)
		wantRows, wantExempt := 1, 0
		switch {
		case c.cleared:
			wantRows, wantExempt = 0, 1
		case c.skipped:
			wantRows = 0
		}
		if len(rows) != wantRows || len(exempt) != wantExempt {
			t.Errorf("%s: rows %+v, exempt %q", name, rows, exempt)
		}
	}
}

// TestAnUnreadRuleTheFindingListsIsCountedOnce holds the closing line's number.
func TestAnUnreadRuleTheFindingListsIsCountedOnce(t *testing.T) {
	t.Parallel()
	unread := []model.RuleID{"a.b.1", "a.b.2"}
	rules := []unjudgedRule{{"a.b.1", "no CI step", "a step"}}
	out := notJudgedByAny(model.ProjectCheck{Unread: unread}, rules)
	out.Unread = notListed(out.Unread, rules)
	if got := out.NotJudged(); got != 2 {
		t.Errorf("not judged = %d, want 2", got)
	}
	if unread[0] != "a.b.1" {
		t.Errorf("the list given was changed: %q", unread)
	}
}
