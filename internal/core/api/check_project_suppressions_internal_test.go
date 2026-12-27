package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestANewIgnoreCommentWantsAWaiverThatClearsItsRule. Risk: one ignore
// comment turns a red build green with no reason, owner or end.
func TestANewIgnoreCommentWantsAWaiverThatClearsItsRule(t *testing.T) {
	t.Parallel()
	const kind = "nolint directive"
	line := func(n int, file, text string) audit.Counted {
		return audit.Counted{Kind: kind, File: file, Line: n, Text: text}
	}
	open := func(id, rule, path, expiry string) model.Waiver {
		return model.Waiver{ID: id, Rule: rule, Path: path, Expiry: expiry, State: model.WaiverActive}
	}
	waivers := []model.Waiver{
		open("w-1", "go.a.1", "a.go", "2027-01-01"),
		open("w-2", "go.b.1", "a.go", "2027-01-01"),
		open("w-3", "go.a.1", "other.go", "2027-01-01"),
		open("w-4", "go.a.1", "a.go", "2026-01-01"),
		open("w-5", "go.old.1", "a.go", "2027-01-01"),
		{ID: "w-6", Rule: "go.a.1", Path: "a.go", Expiry: "2027-01-01", State: model.WaiverClosed},
	}
	rules := []model.Rule{
		{ID: "go.a.1", Strength: model.Must, Status: model.Active},
		{ID: "go.b.1", Strength: model.Should, Status: model.Active},
		{ID: "go.old.1", Status: model.Retired, ReplacedBy: "go.a.1"},
	}
	s := suppressions{
		rows: []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}}, rules: rules, waivers: waivers,
		bound: []audit.Binding{{Rule: "go.b.1", Tool: "lint", Key: "bb"}, {Rule: "go.a.1", Tool: "lint", Key: "aa"}},
		today: "2026-12-24", say: func(s string) string { return s },
	}
	lines := &ignoreLines{clears: s.clears, whole: true}
	kept := lines.take([]audit.Counted{line(1, "a.go", "x() //nolint:aa // old")}, []audit.Counted{
		line(9, "a.go", "x() //nolint:aa // old"),
		line(2, "a.go", "x() //nolint:aa"),
		line(3, "a.go", "x() //nolint:aa // w-1"),
		line(4, "a.go", "x() //nolint:aa // w-2"),
		line(5, "a.go", "x() //nolint:aa // w-3"),
		line(6, "a.go", "x() //nolint:aa // w-4"),
		line(7, "a.go", "x() //nolint:aa // w-5"),
		line(8, "a.go", "x() //nolint:bb"),
		line(10, "a.go", "x() //nolint:unbound"),
		line(11, "a.go", "x() //nolint // w-1"),
		line(12, "a.go", "x() //nolint"),
		line(13, "a.go", "x() //nolint // w-2"),
		line(14, "a.go", "x() //nolint:aa // w-6"),
	})
	// every line, old and new, counts for its rule, and those a waiver clears
	// are not among the uncited
	rows := []model.SuppressedRule{{Rule: "go.a.1", Count: 11, Uncited: 9}, {Rule: "go.b.1", Count: 1, Uncited: 1}}
	if got := suppressionChecks(s, lines, model.ProjectCheck{}).Suppressed; !slices.Equal(got, rows) {
		t.Errorf("the suppressions by rule are %+v, want %+v", got, rows)
	}
	// the counts are not given what a waiver clears: lines 3 and 11
	if len(kept) != 11 || slices.ContainsFunc(kept, func(c audit.Counted) bool { return c.Line == 3 || c.Line == 11 }) {
		t.Errorf("left for the counts: %v", kept)
	}
	got := suppressionChecks(s, lines, model.ProjectCheck{})
	want := map[int]string{
		2:  "cites no open waiver's id",
		4:  "cites w-2, which is of another rule",
		5:  "cites w-3, which covers another path",
		6:  "cites w-4, which has expired",
		7:  "cites w-5, which is of a rule that was retired; its successor is go.a.1",
		8:  "cites no open waiver's id", // a should rule, printed
		12: "cites no open waiver's id", // a bare line wants a must rule's waiver
		13: "cites w-2, which is of another rule",
		14: "cites w-6, which is not open",
	}
	red := map[int]string{}
	for _, f := range got.Findings {
		if f.Advisory != (f.Rule == "go.b.1") {
			t.Errorf("line %d, %s: advisory %t", f.Line, f.Rule, f.Advisory)
		}
		if f.Fails() != (f.Rule != "go.b.1") {
			t.Errorf("line %d, %s: fails %t", f.Line, f.Rule, f.Fails())
		}
		if (f.Kind == model.GateWaiverSuppression) != (f.Rule != "go.b.1") {
			t.Errorf("line %d, %s: kind %s", f.Line, f.Rule, f.Kind)
		}
		red[f.Line] = f.Msg
		if !strings.Contains(f.Fix, "gragas waive "+string(f.Rule)+" --path a.go") {
			t.Errorf("line %d: fix %q", f.Line, f.Fix)
		}
	}
	for n, why := range want {
		if !strings.HasSuffix(red[n], why) {
			t.Errorf("line %d: %q, want it to end %q", n, red[n], why)
		}
	}
	if len(got.Findings) != len(want) {
		t.Errorf("findings %v, want lines %v", red, want)
	}
	if len(got.Exempt) != 1 || !strings.Contains(got.Exempt[0], "a.go:9") {
		t.Errorf("listed %q, want the one old line", got.Exempt)
	}

	// a name the mask changes cannot be typed, so the fix says it in words
	s.say = func(p string) string { return strings.Replace(p, "a.go", "x.go", 1) }
	masked := suppressionChecks(s, &ignoreLines{New: []audit.Counted{line(2, "a.go", "x() //nolint:aa")}}, model.ProjectCheck{})
	if len(masked.Findings) != 1 || !strings.Contains(masked.Findings[0].Fix, "go.a.1, --path naming that file,") {
		t.Errorf("masked: %+v", masked.Findings)
	}
	ignoreFormsSilence(t)
	ignoreLinesPairByFile(t)
	ignoreKindsShareALine(t)
	ignoreIDHidesNoRule(t)
	ignoreIsOfItsUnit(t)
}

// ignoreIDHidesNoRule: a name a binding answers to stays a name, though a
// waiver of any state has it as its id.
func ignoreIDHidesNoRule(t *testing.T) {
	t.Helper()
	s := suppressions{
		rows:  []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}},
		rules: []model.Rule{{ID: "go.a.1", Strength: model.Must, Status: model.Active}},
		waivers: []model.Waiver{
			{ID: "aa", Rule: "go.a.1", Path: "a.go", Expiry: "2027-01-01", State: model.WaiverClosed},
			{ID: "AA", Rule: "go.a.1", Path: "a.go", Expiry: "2027-01-01", State: model.WaiverClosed},
		},
		bound: []audit.Binding{{Rule: "go.a.1", Tool: "lint", Key: "aa"}},
		today: "2026-12-24", say: func(s string) string { return s },
	}
	for _, text := range []string{"x() //nolint:aa,unbound", "x() //nolint:AA,unbound"} {
		got := suppressionChecks(s, &ignoreLines{New: []audit.Counted{{Kind: audit.DirectiveKind("nolint"), File: "a.go", Line: 1, Text: text}}}, model.ProjectCheck{})
		if len(got.Findings) != 1 || got.Findings[0].Rule != "go.a.1" || !got.Findings[0].Fails() {
			t.Errorf("%q: %+v, want one finding of go.a.1 that fails", text, got.Findings)
		}
	}
}

// ignoreIsOfItsUnit: a must rule ends the check only where it is judged in
// the unit of the comment's file, asked by the path from the repository's
// root. Elsewhere the comment is listed.
func ignoreIsOfItsUnit(t *testing.T) {
	t.Helper()
	must := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active}
	}
	s := suppressions{
		rows:   []Reader{{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}}},
		rules:  []model.Rule{must("go.a.1"), must("go.c.1")},
		bound:  []audit.Binding{{Rule: "go.a.1", Tool: "lint", Key: "aa"}, {Rule: "go.c.1", Tool: "lint", Key: "cc"}},
		folder: "p", today: "2026-12-24", say: func(s string) string { return s },
		unitOf: func(rule, file string) audit.Unit {
			switch {
			case rule == "go.a.1" && strings.HasPrefix(file, "p/b/"):
				return audit.UnitOutside
			case rule == "go.a.1" && strings.HasPrefix(file, "p/c/"):
				return audit.UnitLifted
			}
			return audit.UnitJudged
		},
	}
	for _, tc := range []struct {
		file, text, rule string
		fails            bool
	}{
		{"p/a/x.go", "x() //nolint:aa", "go.a.1", true},
		{"p/b/x.go", "x() //nolint:aa", "go.a.1", false},
		{"p/c/x.go", "x() //nolint:aa", "go.a.1", false},
		{"p/b/x.go", "x() //nolint", "go.c.1", true},
	} {
		got := suppressionChecks(s, &ignoreLines{New: []audit.Counted{{Kind: audit.DirectiveKind("nolint"), File: tc.file, Line: 1, Text: tc.text}}}, model.ProjectCheck{})
		if len(got.Findings) != 1 {
			t.Errorf("%s %q: findings %+v, want one", tc.file, tc.text, got.Findings)
			continue
		}
		f := got.Findings[0]
		if string(f.Rule) != tc.rule || f.Fails() != tc.fails || f.Advisory == tc.fails || (f.Kind == model.GateWaiverSuppression) != tc.fails {
			t.Errorf("%s %q: %s, kind %s, advisory %t, fails %t, want %s, fails %t", tc.file, tc.text, f.Rule, f.Kind, f.Advisory, f.Fails(), tc.rule, tc.fails)
		}
	}
}

// ignoreFormsSilence is what each kind of comment silences, as its tool reads
// it. The words are joined where written out they would count here.
func ignoreFormsSilence(t *testing.T) {
	t.Helper()
	must := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active}
	}
	s := suppressions{
		rows: []Reader{
			{Tool: "lint", Directive: "nolint", Lists: map[string]string{"nolint": listColon}},
			{Tool: "es", Forms: []model.CommentForm{
				{Kind: "eslint-disable", Words: []string{"eslint-disable", "eslint-disable-line"}},
				{Kind: "eslint rule", Words: []string{"eslint "}},
			}, Lists: map[string]string{"eslint-disable": listSpace, "eslint rule": listSettings}},
			{Tool: "sg", Forms: []model.CommentForm{{Kind: "sg", Words: []string{"ast-grep" + "-ignore"}}}, Lists: map[string]string{"sg": listColon}},
			{Tool: "ts", Forms: []model.CommentForm{{Kind: "ts", Words: []string{"@ts-ignore"}}}},
			{Tool: "leaks", Forms: []model.CommentForm{{Kind: "leaks", Words: []string{"gitleaks\x3aallow"}}}},
		},
		rules: []model.Rule{must("go.e.1"), must("js.c.1"), must("js.a.1"), must("sg.r.1"), must("ts.t.1"), must("sec.s.1")},
		bound: []audit.Binding{
			{Rule: "go.e.1", Tool: "lint", Key: "errcheck"},
			{Rule: "js.c.1", Tool: "es", Key: "no-console"},
			{Rule: "js.a.1", Tool: "es", Key: "no-alert"},
			{Rule: "sg.r.1", Tool: "sg", Key: "r1"},
			{Rule: "ts.t.1", Tool: "ts", Key: "checked"},
			{Rule: "sec.s.1", Tool: "leaks", Key: "key"},
		},
		today: "2026-12-24",
	}
	for _, tc := range []struct{ kind, text, want string }{
		{"nolint", "//nolint legacy", "go.e.1"},
		{"nolint", "//nolint:legacy", ""},
		{"nolint", "//nolint:ErrCheck", "go.e.1"},
		{"nolint", "//nolint:ALL", "go.e.1"},
		{"eslint-disable", "// eslint-disable-line legacy", ""},
		{"eslint-disable", "// eslint-disable-line:legacy", "js.c.1"},
		{"eslint-disable", "/* eslint-disable-line x */ /* eslint-disable-line no-console */", "js.c.1"},
		{"eslint rule", `/* eslint no-alert: "error", no-console: 0 */`, "js.c.1"},
		{"eslint rule", `/* eslint no-alert: 2, x: ["error", "//a"], no-console: "off" */`, "js.c.1"},
		{"eslint rule", `/* eslint no-alert: "error" */`, ""},
		{"eslint rule", `/* eslint no-alert: 2 no-console: 0 */`, "js.c.1"},
		{"sg", "// ast-grep" + "-ignore legacy", "sg.r.1"},
		{"sg", "// ast-grep" + "-ignore: legacy", ""},
		{"ts", "// @ts-ignore legacy", "ts.t.1"},
		{"leaks", "x # gitleaks\x3aallow legacy", "sec.s.1"},
	} {
		var got []string
		for _, x := range s.judge(audit.Counted{Kind: audit.DirectiveKind(tc.kind), Text: tc.text}) {
			got = append(got, string(x.rule.ID))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%q silences %v, want %q", tc.text, got, tc.want)
		}
	}
}

// ignoreLinesPairByFile: a comment taken out of one file pays for none in
// another, unless that file is gone, which is a move.
func ignoreLinesPairByFile(t *testing.T) {
	t.Helper()
	at := func(file string) []audit.Counted {
		return []audit.Counted{{Kind: audit.DirectiveKind("nolint"), File: file, Line: 1, Text: "//nolint:aa"}}
	}
	for _, tc := range []struct {
		name string
		here map[string]bool
		news int
	}{
		{"taken out of a file that stays", map[string]bool{"a.go": true, "b.go": true}, 1},
		{"the file moved", map[string]bool{"b.go": true}, 0},
	} {
		l := &ignoreLines{here: tc.here}
		l.take(at("a.go"), at("b.go"))
		if len(l.New) != tc.news {
			t.Errorf("%s: new %v, want %d", tc.name, l.New, tc.news)
		}
	}
}

// ignoreKindsShareALine: comments of two kinds in one line are each counted,
// so neither hides the other.
func ignoreKindsShareALine(t *testing.T) {
	t.Helper()
	form := func(kind, word string) model.CommentForm {
		return model.CommentForm{Kind: kind, Words: []string{word}, After: []string{"/*"}, Files: []string{"*.js"}}
	}
	count := audit.NewCounter([]audit.Counting{{Forms: []model.CommentForm{
		form("eslint rule", "eslint "), form("eslint-disable", "eslint-disable-line"),
	}}})
	var got []string
	for _, c := range count(audit.Doc{Path: "a.js", Text: "/* eslint no-x: \"error\" */ /* eslint-disable-line no-y */\n"}) {
		got = append(got, c.Kind)
	}
	slices.Sort(got)
	want := []string{audit.DirectiveKind("eslint rule"), audit.DirectiveKind("eslint-disable")}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("counted %v, want %v", got, want)
	}
}

// TestLinesNotToldFromTheReleasesAreNotWhole: where a build failed, the lines
// gragas wrote are counted with the project's own.
//
// Risk: the holds file counts the release's ignore lines as suppressions.
func TestLinesNotToldFromTheReleasesAreNotWhole(t *testing.T) {
	t.Parallel()
	for whole, unsaid := range map[bool][]string{true: nil, false: {"the rows were not told apart"}} {
		l := &ignoreLines{}
		l.compared(RepoAudit{}, nil, nil, unsaid)
		if l.whole != whole {
			t.Errorf("with %q unsaid, whole %v; want %v", unsaid, l.whole, whole)
		}
	}
}
