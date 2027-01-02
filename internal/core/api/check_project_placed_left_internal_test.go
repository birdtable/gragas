package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A must rule left out of a placed file is counted as not judged. Where the
// project can have it written there, the run is not ready. Planted failure: the
// line listed with no rule, and the run done.
func TestAMustRuleLeftOutOfAPlacedFileIsNotJudged(t *testing.T) {
	t.Parallel()
	for _, ends := range []bool{true, false} {
		c := &placedCheck{rulesOf: func(string) (int, []model.RuleID) { return 2, []model.RuleID{"go.errors.1"} }}
		c.leftOut(lackingLine{tool: "lint-a", rules: []model.RuleID{"go.errors.1", "go.errors.9"}, msg: "left out", ends: ends})
		word := model.Done
		if ends {
			word = model.NotReady
		}
		if !slices.Equal(c.out.Unread, []model.RuleID{"go.errors.1"}) || c.out.Word() != word {
			t.Errorf("ends %v: unread %v, ends %q", ends, c.out.Unread, c.out.Word())
		}
	}
}

// A tool's placed files that the release can't be held to, and a placed file
// that can't be read, leave a must rule of the tool not judged: the run is not
// ready, and with no must rule it is done. Planted failure: either row said
// alone, and the run done.
func TestAPlacedFileThatWasNotHeldEndsNotReadyOverAMustRule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{"README": "x\n"})
	shut := answering{w.Ports().Tree, nil, errors.New("shut")}
	for name, hold := range map[string]func(c *placedCheck){
		"the release refuses the pin's places": func(c *placedCheck) {
			if looked, err := c.eachTool(t.Context(), nil); looked || err != nil {
				t.Errorf("the tool reads as looked at: %v, %v", looked, err)
			}
		},
		"the file can't be read": func(c *placedCheck) { c.bytes(project.PlaceFile{Tool: "lint-a", Name: "a.json"}) },
	} {
		for _, must := range [][]model.RuleID{{"go.errors.1"}, nil} {
			c := &placedCheck{tree: shut, from: toPlace{builds: []string{"lint-a"}}, unheld: map[string]bool{"lint-a": true},
				off: map[string]bool{"lint-a": true}, hooks: &[]model.WiringLine{}, rulesOf: func(string) (int, []model.RuleID) { return 2, must }}
			c.l.Root, c.l.Records.Lock = root, &model.LockRecord{}
			hold(c)
			word := model.Done
			if len(must) > 0 {
				word = model.NotReady
			}
			if len(c.out.NotChecked) != 1 || !slices.Equal(c.out.Unread, must) || c.out.Word() != word {
				t.Errorf("%s, must rules %v: rows %+v, unread %v, ends %q, want %q", name, must, c.out.NotChecked, c.out.Unread, c.out.Word(), word)
			}
		}
	}
}

// linesOf is the words of each line.
func linesOf(left []lackingLine) []string {
	var out []string
	for _, l := range left {
		out = append(out, l.msg)
	}
	return out
}

// placedWaitsBook has three rules that wait for views: a.b.1 and a.b.2 in
// force, a.b.3 a should rule, and a.b.9, whose mark makes it a release with
// marks. a.b.1 looks for *.tsx, a.b.2 for *.go; a.b.1 has a binding of a second
// tool, which marks nothing where unmarked is set.
func placedWaitsBook(unmarked, markless bool) (model.Book, map[waitingBinding]bool) {
	waits := map[waitingBinding]bool{}
	var rules []model.Rule
	for _, r := range []struct{ id, mark string }{{"a.b.1", "**/*.tsx"}, {"a.b.2", "**/*.go"}, {"a.b.3", "**/*.tsx"}} {
		rule := model.Rule{ID: model.RuleID(r.id), Status: model.Active, Strength: model.Must}
		for _, tool := range []string{"lint-a", "lint-b"} {
			bd := model.Binding{Tool: tool, Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}
			if !markless && (tool == "lint-a" || !unmarked) {
				bd.ShownBy = []model.ShownMark{{Path: r.mark}}
			}
			rule.Bindings = append(rule.Bindings, bd)
			waits[waitingBinding{r.id, tool, "k"}] = true
		}
		rules = append(rules, rule)
	}
	return model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["a"]`}}}, Rules: rules}, waits
}

// A must rule left out of a placed file for a place nobody named is weighed by
// the release's marks, rule by rule (docs/spec.md: "`check` is red over a
// waiting must rule only where the project shows it has the thing, or the
// release forgot to say what shows it, or the files cannot be read"). a.b.1 and
// a.b.2 are must rules of the tool, a.b.3 a should one.
//
// Risk: every project is red for good, or a rule is red nowhere or said nowhere.
func TestAWaitingRuleLeftOutOfAPlacedFileIsWeighedByItsMarks(t *testing.T) {
	t.Parallel()
	const standing = " is not judged: nothing shows that the project has views"
	for name, c := range map[string]struct {
		left               []model.RuleID
		files              []string
		unmarked, markless bool
		unlisted           bool
		word               model.Word
		row                string // what the row that ends the run says
		named              string // the rules that row names as not judged
		lines              []string
		// own is the mark of lint-a's binding of a.b.1, which is then not among
		// the waiting ones: a tool its plugin does not read
		own []model.ShownMark
		not bool
	}{
		"nothing shows the thing": {left: []model.RuleID{"a.b.1"}, word: model.Done, lines: []string{"a.b.1" + standing}},
		"a mark is there":         {left: []model.RuleID{"a.b.1"}, files: []string{"p.tsx"}, word: model.NotReady, row: "a.b.1 waits for views, and p.tsx is there", named: "a.b.1"},
		// the second tool's binding counts though only the first tool's file is placed
		"a binding of another tool with no mark": {left: []model.RuleID{"a.b.1"}, unmarked: true, word: model.NotReady, row: "a.b.1 waits for views", named: "a.b.1"},
		"files that can't be listed":             {left: []model.RuleID{"a.b.1"}, unlisted: true, word: model.NotReady, row: "and the project's files could not be listed", named: "a.b.1"},
		"a release with no marks":                {left: []model.RuleID{"a.b.1"}, markless: true, word: model.NotReady, row: "leaves out a.b.1", named: "a.b.1"},
		"a should rule alone":                    {left: []model.RuleID{"a.b.3"}, files: []string{"p.tsx"}, word: model.Done, lines: []string{"leaves out a.b.3"}},
		// one line of the places' name holds both rules
		"one of two rules ends the run": {left: []model.RuleID{"a.b.1", "a.b.2", "a.b.3"}, files: []string{"a.go"}, word: model.NotReady,
			row: "leaves out a.b.2, a.b.3; a.b.2 waits for views, and a.go is there", named: "a.b.2", lines: []string{"a.b.1" + standing}},
		"nothing shows either": {left: []model.RuleID{"a.b.1", "a.b.2", "a.b.3"}, word: model.Done,
			lines: []string{"a.b.1" + standing, "a.b.2" + standing, "leaves out a.b.3"}},
		// the placed tool's own binding is asked too, where no read of the tool
		// counts it as waiting
		"not read, its mark is there": {left: []model.RuleID{"a.b.1"}, files: []string{"a.go"}, not: true, own: []model.ShownMark{{Path: "**/*.go"}},
			word: model.NotReady, row: "a.b.1 waits for views, and a.go is there", named: "a.b.1"},
		"not read, it has no mark": {left: []model.RuleID{"a.b.1"}, not: true, word: model.NotReady, row: "a.b.1 waits for views", named: "a.b.1"},
		"not read, nothing shows the thing": {left: []model.RuleID{"a.b.1"}, files: []string{"a.go"}, not: true, own: []model.ShownMark{{Path: "**/*.vue"}},
			word: model.Done, lines: []string{"a.b.1" + standing}},
	} {
		book, waits := placedWaitsBook(c.unmarked, c.markless)
		if c.not {
			book.Rules[0].Bindings[0].ShownBy = c.own
			delete(waits, waitingBinding{"a.b.1", "lint-a", "k"})
		}
		look := waitingLook{known: !c.unlisted, look: func() markLook { return markLook{paths: c.files} }}
		check := &placedCheck{waiting: weighedBy(book, pluginTools{waits: waits}, look),
			rulesOf: func(string) (int, []model.RuleID) { return 2, []model.RuleID{"a.b.1", "a.b.2"} }}
		line := lackingLine{tool: "lint-a", rules: c.left, ends: true, msg: "leaves out " + idList(c.left),
			without: func(ids []model.RuleID) string { return "leaves out " + idList(ids) }}
		check.leftOut(line)
		var rows, lines []string
		for _, n := range check.out.NotChecked {
			if n.Tool != "" {
				rows = append(rows, n.Msg)
			} else {
				lines = append(lines, n.Msg)
			}
		}
		if check.out.Word() != c.word || (len(rows) == 1) != (c.row != "") || c.row != "" && (!strings.Contains(rows[0], c.row) || !strings.HasSuffix(rows[0], "; not judged: "+c.named)) {
			t.Errorf("%s: ends %q with the rows %q", name, check.out.Word(), rows)
		}
		if !slices.EqualFunc(lines, c.lines, strings.Contains) {
			t.Errorf("%s: lines %q, want %q", name, lines, c.lines)
		}
		var unread []model.RuleID
		for _, id := range c.left {
			if id != "a.b.3" {
				unread = append(unread, id)
			}
		}
		slices.Sort(check.out.Unread)
		if !slices.Equal(check.out.Unread, unread) {
			t.Errorf("%s: unread %v, want %v", name, check.out.Unread, unread)
		}
	}
}

// A rule two tools' files lack has one standing line, also where another binding
// judged it, and unplacedRules says no second one.
//
// Risk: the rule is on two lines, or, judged elsewhere, on none.
func TestAStandingLineOfAPlacedRuleIsSaidOnce(t *testing.T) {
	t.Parallel()
	book, waits := placedWaitsBook(false, false)
	book.Rules = book.Rules[:1]
	book.Rules = append(book.Rules, model.Rule{ID: "a.b.9", Bindings: []model.Binding{{ShownBy: []model.ShownMark{{Path: "x"}}}}})
	look := waitingLook{known: true, look: func() markLook { return markLook{} }}
	by := pluginTools{waits: waits}
	check := &placedCheck{waiting: weighedBy(book, by, look), rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a.b.1"} }}
	for _, tool := range []string{"lint-a", "lint-b"} {
		check.leftOut(lackingLine{tool: tool, rules: []model.RuleID{"a.b.1"}, ends: true,
			without: func([]model.RuleID) string { return "left out" }})
	}
	if len(check.out.NotChecked) != 1 {
		t.Errorf("rows %+v", check.out.NotChecked)
	}
	inPlay := []audit.Binding{{Rule: "a.b.1", Tool: "lint-a", Key: "k"}}
	for _, elsewhere := range []bool{false, true} {
		_, _, said := unplacedRules(book, inPlay, by, model.ProjectCheck{},
			heldOff{func(model.RuleID) bool { return elsewhere }, noRow, nil, check.waiting.said}, look)
		if len(said) != 0 {
			t.Errorf("judged elsewhere %v: said again %+v", elsewhere, said)
		}
	}
}

// idList is the ids, parted by commas.
func idList(ids []model.RuleID) string {
	said := make([]string, len(ids))
	for i, id := range ids {
		said[i] = string(id)
	}
	return strings.Join(said, ", ")
}
