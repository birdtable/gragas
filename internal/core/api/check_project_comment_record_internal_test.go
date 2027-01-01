package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARecordedCommentExcusesOnlyTheChangeThatWroteIt: where the record marks
// a tool, a comment past its count fails for a must and a should rule, older
// than the merge base or not; a recorded one is excused when new only where
// the merge base's record lacks the mark.
//
// Risk: the record turns a red comment green long after it was written.
func TestARecordedCommentExcusesOnlyTheChangeThatWroteIt(t *testing.T) {
	t.Parallel()
	const kind = "nolint directive"
	line := func(n int, text string) audit.Counted {
		return audit.Counted{Kind: kind, File: "web/a.go", Line: n, Text: text}
	}
	const must, should = "x() //nolint:aa", "y() //nolint:bb"
	held := func(rule, text string) project.WeakerLine {
		return project.WeakerLine{Tool: "lint", Rule: rule, File: "a.go", Text: text}
	}
	s := suppressions{
		rows:   []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}},
		rules:  []model.Rule{{ID: "go.a.1", Strength: model.Must, Status: model.Active}, {ID: "go.b.1", Strength: model.Should, Status: model.Active}},
		bound:  []audit.Binding{{Rule: "go.a.1", Tool: "lint", Key: "aa"}, {Rule: "go.b.1", Tool: "lint", Key: "bb"}},
		folder: "web", today: "2026-12-30", say: func(s string) string { return s },
	}
	marked := func(fresh bool) commentRecord {
		return commentRecord{marked: map[string]bool{"lint": true}, fresh: map[string]bool{"lint": fresh},
			lines: []project.WeakerLine{held("go.a.1", must), held("go.b.1", should)}}
	}
	// bare names no entry, and so takes whichever rule its tool holds first
	const bare = "z() //nolint"
	outside := func(n int, text string) audit.Counted {
		return audit.Counted{Kind: kind, File: "api/a.go", Line: n, Text: text}
	}
	colon := audit.Counted{Kind: kind, File: "web/a:b.go", Line: 1, Text: must}
	recorded := func(lines ...project.WeakerLine) commentRecord {
		return commentRecord{marked: map[string]bool{"lint": true}, fresh: map[string]bool{}, lines: lines}
	}
	for name, c := range map[string]struct {
		record   commentRecord
		was, now []audit.Counted
		// fails are the lines that end the check, listed those only said
		fails, listed []int
		// first binds another must rule before those the record was written by
		first bool
		// excused is how many new comments the record is said to excuse
		excused int
	}{
		"no record: as before":      {commentRecord{}, nil, []audit.Counted{line(1, must), line(2, should)}, []int{1}, []int{2}, false, 0},
		"written by this change":    {marked(true), nil, []audit.Counted{line(1, must), line(2, should)}, nil, nil, false, 2},
		"moved, at the base":        {marked(false), []audit.Counted{line(1, must)}, []audit.Counted{line(9, must)}, nil, nil, false, 0},
		"put back later":            {marked(false), nil, []audit.Counted{line(1, must), line(2, should)}, []int{1, 2}, nil, false, 0},
		"one more than recorded":    {marked(true), nil, []audit.Counted{line(1, must), line(2, must)}, []int{2}, nil, false, 1},
		"outside the folder, new":   {marked(false), nil, []audit.Counted{outside(1, must), outside(2, should)}, []int{1}, []int{2}, false, 0},
		"outside the folder, there": {marked(false), []audit.Counted{outside(1, must)}, []audit.Counted{outside(1, must)}, nil, nil, false, 0},
		"a path with a colon":       {marked(false), []audit.Counted{colon}, []audit.Counted{colon}, nil, nil, false, 0},
		"no entry, a rule before it": {recorded(held("go.a.1", bare)), []audit.Counted{line(1, bare)}, []audit.Counted{line(1, bare)},
			nil, nil, true, 0},
		"no entry, one line for two": {recorded(held("go.a.1", bare)), []audit.Counted{line(1, bare), line(2, bare)},
			[]audit.Counted{line(1, bare), line(2, bare)}, []int{2}, nil, true, 0},
		"an entry, by its rule": {recorded(held("go.b.1", must)), []audit.Counted{line(1, must)}, []audit.Counted{line(1, must)},
			[]int{1}, nil, false, 0},
		"at the base, past the record": {marked(false), []audit.Counted{line(1, must), line(2, must)}, []audit.Counted{line(1, must), line(2, must)}, []int{2}, nil, false, 0},
	} {
		s := s
		s.comments = c.record
		if c.first {
			s.rules = append([]model.Rule{{ID: "go.0.1", Strength: model.Must, Status: model.Active}}, s.rules...)
			s.bound = append([]audit.Binding{{Rule: "go.0.1", Tool: "lint", Key: "zz"}}, s.bound...)
		}
		lines := &ignoreLines{clears: s.clears, whole: true}
		lines.take(c.was, c.now)
		var fails, listed []int
		got := suppressionChecks(s, lines, model.ProjectCheck{})
		excused := 0
		for _, said := range got.Exempt {
			if strings.HasSuffix(said, "new since the merge base, and excused by the record this change writes") {
				excused++
			}
		}
		if excused != c.excused {
			t.Errorf("%s: %d excused comments are named, want %d: %q", name, excused, c.excused, got.Exempt)
		}
		for _, f := range got.Findings {
			if f.Advisory {
				listed = append(listed, f.Line)
			} else {
				fails = append(fails, f.Line)
			}
		}
		slices.Sort(fails)
		taken := []string(nil)
		if c.record.fresh["lint"] {
			taken = []string{"go.a.1 (lint): this change writes 1 comment(s) that switch it off into the record",
				"go.b.1 (lint): this change writes 1 comment(s) that switch it off into the record"}
		}
		if got := c.record.taken(); !slices.Equal(got, taken) {
			t.Errorf("%s: taken in %q, want %q", name, got, taken)
		}
		if !slices.Equal(fails, c.fails) || !slices.Equal(listed, c.listed) {
			t.Errorf("%s: fails %v, listed %v; want %v and %v", name, fails, listed, c.fails, c.listed)
		}
	}
}

// TestAnUnnamedCommentTakesTheLowestRulesLine: of two recorded lines with one
// tool, file and text, the one under the lowest rule id goes first.
//
// Risk: which record a comment uses up is chance.
func TestAnUnnamedCommentTakesTheLowestRulesLine(t *testing.T) {
	t.Parallel()
	line := func(rule string) project.WeakerLine {
		return project.WeakerLine{Tool: "lint", Rule: rule, File: "a.go", Text: "x() //nolint"}
	}
	for range 32 {
		held := map[project.WeakerLine]int{line("go.c.1"): 1, line("go.b.1"): 1, line("go.d.1"): 1}
		if !takeHeld(held, line("go.z.1"), true) || held[line("go.b.1")] != 0 {
			t.Fatalf("left %v, want go.b.1's line used", held)
		}
	}
}

// TestARecordedLineStaysWithItsOwnRule: a release retires a rule, replaced_by
// another that binds the same entry. A comment and a weaker line recorded for
// the old rule are none of the new one's (S40). A comment that names no entry
// is held by its tool, file and text, whatever the rule.
//
// Risk: a new rule is silenced by a yes the project gave another.
func TestARecordedLineStaysWithItsOwnRule(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "go.a.1", Status: model.Retired, ReplacedBy: "go.z.1"},
		{ID: "go.z.1", Strength: model.Must, Status: model.Active},
	}
	for text, want := range map[string]int{"x() //nolint:aa": 1, "x() //nolint": 0} {
		s := suppressions{
			rows:  []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}},
			rules: rules, bound: []audit.Binding{{Rule: "go.z.1", Tool: "lint", Key: "aa"}},
			today: "2026-12-30", say: func(s string) string { return s },
			comments: commentRecord{marked: map[string]bool{"lint": true}, fresh: map[string]bool{},
				lines: []project.WeakerLine{{Tool: "lint", Rule: "go.a.1", File: "a.go", Text: text}}},
		}
		lines := &ignoreLines{clears: s.clears, whole: true}
		comment := []audit.Counted{{Kind: "nolint directive", File: "a.go", Line: 1, Text: text}}
		lines.take(comment, comment)
		got := suppressionChecks(s, lines, model.ProjectCheck{}).Findings
		if len(got) != want || want == 1 && got[0].Rule != "go.z.1" {
			t.Errorf("%s: %d findings %+v, want %d of go.z.1", text, len(got), got, want)
		}
	}
	w := porttest.NewWorld(t)
	root := w.Seed("own", map[string]string{".gragas/baseline.jsonl": `{"format":1,"kind":"tool","tool":"one"}` + "\n" +
		`{"file":"a.conf","folder":"","format":1,"kind":"weaker","rule":"go.a.1","text":"a off","theirs":"\"off\"","tool":"one"}` + "\n"})
	found := project.WeakerLine{Tool: "one", Rule: "go.z.1", File: "a.conf", Text: "a off", Theirs: `"off"`}
	c := &placedCheck{tree: w.Ports().Tree, out: model.ProjectCheck{Findings: []model.GateFinding{{}}},
		weak: []weakerFound{{tool: "one", rule: "go.z.1", lines: []project.WeakerLine{found}}}}
	c.l.Root = root
	c.in.book.Rules = rules
	c.weighRecord(t.Context())
	if c.out.Findings[0].Recorded || c.out.Findings[0].Advisory {
		t.Errorf("the weaker line is taken as the old rule's record: %+v", c.out.Findings[0])
	}
}
