package coreapi

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestANewLineOfAnIgnoreFileWantsAWaiverForWhatItLeavesOut. Risk: a line in
// a tool's ignore file leaves a finding out with nobody's yes, or one yes
// opens the file to every later line.
func TestANewLineOfAnIgnoreFileWantsAWaiverForWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	rows := []Reader{{Tool: "scan", Kind: kindCountOnly, Ignores: []string{".scanignore"}, Lists: map[string]string{".scanignore": listFingerprint}}}
	waiver := func(rule, path string) model.Skip { return skipAt(rule, path, "2027-01-01") }
	// sec.a.1 names the tool's rule key-a; sec.b.1 holds its whole set;
	// sec.c.1 is no must rule and names another
	s := suppressions{
		rows: rows,
		rules: []model.Rule{
			{ID: "sec.a.1", Strength: model.Must, Status: model.Active},
			{ID: "sec.b.1", Strength: model.Must, Status: model.Active},
			{ID: "sec.c.1", Strength: model.Should, Status: model.Active},
		},
		bound: []audit.Binding{{Rule: "sec.a.1", Tool: "scan", Key: "key-a"}, {Rule: "sec.b.1", Tool: "scan", Key: "extend.set"}, {Rule: "sec.c.1", Tool: "scan", Key: "more"}},
		today: "2026-12-24", say: func(s string) string { return s },
	}
	count := audit.NewCounter(countings(Countings(rows)))
	commit := strings.Repeat("a1", 20)
	both := func(path string) []model.Skip {
		return []model.Skip{waiver("sec.a.1", path), waiver("sec.b.1", path)}
	}
	found := func(with suppressions, lines *ignoreLines) []string {
		var got []string
		for _, f := range suppressionChecks(with, lines, model.ProjectCheck{}).Findings {
			got = append(got, string(f.Rule))
		}
		slices.Sort(got)
		return got
	}
	ab := []string{"sec.a.1", "sec.b.1"}

	for name, c := range map[string]struct {
		line    string
		waivers []model.Skip
		want    []string
	}{
		"right file and rules":        {"src/x.env:key-a:3", both("src/x.env"), nil},
		"the narrow rule's alone":     {"src/x.env:key-a:3", []model.Skip{waiver("sec.a.1", "src/x.env")}, []string{"sec.b.1"}},
		"the whole set's alone":       {"src/x.env:key-a:3", []model.Skip{waiver("sec.b.1", "src/x.env")}, []string{"sec.a.1"}},
		"a line with no until":        {"src/x.env:key-a:3", []model.Skip{forGood(waiver("sec.a.1", "src/x.env")), forGood(waiver("sec.b.1", "src/x.env"))}, ab},
		"other file":                  {"src/x.env:key-a:3", both("src/y.env"), ab},
		"the folder above the file":   {"src/x.env:key-a:3", both("src"), ab},
		"the whole project":           {"src/x.env:key-a:3", both("."), ab},
		"at the ignore file alone":    {"src/x.env:key-a:3", both(".scanignore"), ab},
		"with a commit":               {commit + ":src/x.env:key-a:3", both("src/x.env"), nil},
		"a short commit is the path":  {"a1a1a1:src/x.env:key-a:3", both("src/x.env"), ab},
		"a colon in the path":         {"src/a:b.env:key-a:3", both("src/a:b.env"), nil},
		"a rule no binding names":     {"src/x.env:other:3", []model.Skip{waiver("sec.b.1", "src/x.env")}, nil},
		"unreadable":                  {"src/x.env", both("src/x.env"), ab},
		"unreadable, a whole project": {"src/x.env", both("."), ab},
		"unreadable, the ignore file": {"src/x.env", both(".scanignore"), ab},
		"a backslash":                 {`src\x.env:key-a:3`, both("src/x.env"), ab},
		"a dot step":                  {"./src/x.env:key-a:3", both("src/x.env"), ab},
		"above the folder":            {"../x.env:key-a:3", both("x.env"), ab},
		"from the file system's root": {"/x.env:key-a:3", both("x.env"), ab},
	} {
		with := s
		with.skips = c.waivers
		lines := &ignoreLines{clears: with.clears}
		lines.take(nil, count(audit.Doc{Path: ".scanignore", Text: "# why\n\n  " + c.line + "  \r\n"}))
		if got := found(with, lines); !slices.Equal(got, c.want) {
			t.Errorf("%s: findings of %v, want %v", name, got, c.want)
		}
	}

	lines := &ignoreLines{clears: s.clears}
	at := count(audit.Doc{Path: "sub/.ScanIgnore", Text: "src/x.env:key-a:3\n"})
	lines.take(at, at)
	got := suppressionChecks(s, lines, model.ProjectCheck{})
	if len(got.Findings) != 0 || len(got.Exempt) != 3 || !strings.Contains(got.Exempt[0], "name no commit: 1") {
		t.Errorf("a line from the base: findings %v, exempt %v", got.Findings, got.Exempt)
	}

	a := RepoAudit{Counting: Countings(rows)}
	for name, c := range map[string]struct {
		tracked []audit.Tracked
		lost    map[string]string
	}{
		"a link":   {tracked: []audit.Tracked{{Path: ".scanignore", Link: true}}},
		"not read": {lost: map[string]string{"sub/.scanignore": "could not be read"}},
	} {
		lines := &ignoreLines{clears: s.clears}
		lines.linked(a, c.tracked)
		lines.unread(a, c.lost)
		with := s
		with.skips = append(both("."), both(".scanignore")...)
		if got := found(with, lines); !slices.Equal(got, ab) {
			t.Errorf("%s: findings of %v, want %v", name, got, ab)
		}
	}
}

// TestAnIgnoreFileIsNamedAtNoPath. Risk: a row names a file the counts
// never match, and its lines are judged by nothing.
func TestAnIgnoreFileIsNamedAtNoPath(t *testing.T) {
	t.Parallel()
	if got, err := ignoreFilesOf([]any{".scanignore"}); err != nil || !slices.Equal(got, []string{".scanignore"}) {
		t.Errorf("a name: %v %v", got, err)
	}
	for _, bad := range [][]any{nil, {""}, {"a/.scanignore"}, {1}} {
		if _, err := ignoreFilesOf(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// TestTheLineWaiveWritesClearsAFindingUnderALineWithNoEnd: under a skip of the
// whole project with no until, the command a finding names writes a line, and
// the finding is then gone: a file named by an ignore file, one that is gone
// from the tree as well, a folder an ignore pattern leaves out, and a weakened
// place. Risk: a finding whose command does nothing.
func TestTheLineWaiveWritesClearsAFindingUnderALineWithNoEnd(t *testing.T) {
	t.Parallel()
	const today = "2026-12-24"
	rules := []model.Rule{{ID: "go.a.1", Strength: model.Must, Status: model.Active,
		Bindings: []model.Binding{{Fills: map[string]any{"/files": "views"}}}}}
	forever := []model.Skip{forGood(skipAt("go.a.1", ".", ""))}
	rows := []Reader{{Tool: "scan", Kind: kindCountOnly, Ignores: []string{".scanignore"}, Lists: map[string]string{".scanignore": listFingerprint}}}
	count := audit.NewCounter(countings(Countings(rows)))
	with := func(skips []model.Skip) suppressions {
		return suppressions{rows: rows, rules: rules, skips: skips, today: today, say: func(s string) string { return s },
			bound: []audit.Binding{{Rule: "go.a.1", Tool: "scan", Key: "key-a"}}}
	}
	for name, found := range map[string]func([]model.Skip) []model.GateFinding{
		"an ignore file's line": func(skips []model.Skip) []model.GateFinding {
			s := with(skips)
			lines := &ignoreLines{clears: s.clears}
			lines.take(nil, count(audit.Doc{Path: ".scanignore", Text: "gone/x.env:key-a:3\n"}))
			return suppressionChecks(s, lines, model.ProjectCheck{}).Findings
		},
		"a folder an ignore pattern leaves out": func(skips []model.Skip) []model.GateFinding {
			hit := leftOutHit{tool: "scan", path: "gen", folder: true, under: "gen", files: []string{"gen/x.js", "gen/y.js"}, file: ".scanignore", line: 1}
			return suppressionChecks(with(skips), &ignoreLines{leftOut: []leftOutHit{hit}}, model.ProjectCheck{}).Findings
		},
		"a weakened place": func(skips []model.Skip) []model.GateFinding {
			var l project.Loaded
			l.PinPath, l.Pin.Rulebook, l.Pin.Skips = ".gragas/pin.json", "r", skips
			l.Pin.Tags = []string{model.PartDimension + ":go"}
			return placeWeaker(l, baseRules{book: model.Book{Rules: rules}}, weakened{"views", "views", "it is not named now"}, today, model.ProjectCheck{}).Findings
		},
	} {
		before := found(forever)
		if len(before) != 1 {
			t.Fatalf("%s: under the standing line, findings %+v, want 1", name, before)
		}
		named := regexp.MustCompile(`gragas waive go\.a\.1 --path ([^\s'",}]+)`).FindStringSubmatch(fmt.Sprintf("%+v", before[0]))
		if named == nil {
			t.Fatalf("%s: the finding names no command: %+v", name, before[0])
		}
		w, err := project.Waive(forever, model.WaiveRule{Rule: "go.a.1", Path: named[1], Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"}, rules, today)
		if err != nil || w.Already {
			t.Fatalf("%s: waive of %s: %+v, %v; want a line beside the standing one", name, named[1], w, err)
		}
		if after := found(append(slices.Clone(forever), w.Skip)); len(after) != 0 {
			t.Errorf("%s: after waive of %s, findings %+v", name, named[1], after)
		}
	}
}
