package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func levelRules() []model.Rule {
	errs := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}}
	return []model.Rule{
		{ID: "go.errors.1", Aliases: []model.RuleID{"go.old.1"}, Tags: errs},
		{ID: "go.errors.2", Tags: errs},
		{ID: "go.names.1"},
	}
}

// TestTheNearestLineOfLevelHolds. Risk: a line for one rule or one folder is
// passed over for a wider one, and a rule is quieter than the pin says.
func TestTheNearestLineOfLevelHolds(t *testing.T) {
	t.Parallel()
	all := model.PinLevel{For: "all", Is: model.LoudReport}
	subject := model.PinLevel{For: "subject:errors", Is: model.LoudWarn}
	rule := model.PinLevel{For: "rule:go.old.1", Is: model.LoudError}
	app := model.PinLevel{For: "all", Is: model.LoudError, In: []string{"app"}}
	deep := model.PinLevel{For: "all", Is: model.LoudWarn, In: []string{"app/web"}}
	ended := model.PinLevel{For: "rule:go.errors.1", Is: model.LoudReport, Until: "2026-01-31"}
	rules := levelRules()
	for name, c := range map[string]struct {
		lines []model.PinLevel
		rule  int
		day   string
		at    string
		want  model.Loudness
	}{
		"no line":                        {rule: 0},
		"all":                            {lines: []model.PinLevel{all}, rule: 2, want: model.LoudReport},
		"a subject beats all":            {lines: []model.PinLevel{all, subject}, rule: 1, want: model.LoudWarn},
		"a rule beats a subject":         {lines: []model.PinLevel{rule, subject}, rule: 0, want: model.LoudError},
		"a subject of other rules":       {lines: []model.PinLevel{subject}, rule: 2},
		"a folder beats the project":     {lines: []model.PinLevel{all, app}, rule: 2, at: "app/x", want: model.LoudError},
		"a narrower folder":              {lines: []model.PinLevel{app, deep}, rule: 2, at: "app/web", want: model.LoudWarn},
		"outside the folder":             {lines: []model.PinLevel{app}, rule: 2, at: "apps"},
		"a subject beats a folder":       {lines: []model.PinLevel{app, subject}, rule: 0, at: "app", want: model.LoudWarn},
		"two as near, the louder":        {lines: []model.PinLevel{{For: "all", Is: model.LoudError}, all}, rule: 2, want: model.LoudError},
		"on its last day":                {lines: []model.PinLevel{ended}, rule: 0, day: "2026-01-31", want: model.LoudReport},
		"after its last day":             {lines: []model.PinLevel{ended}, rule: 0, day: "2026-02-01"},
		"an end with no day to judge it": {lines: []model.PinLevel{ended}, rule: 0},
	} {
		got, held := project.LevelAt(c.lines, rules[c.rule], c.day, c.at)
		if got.Is != c.want || held != (c.want != "") {
			t.Errorf("%s: %q, held %t, want %q", name, got.Is, held, c.want)
		}
	}
}

// TestARowOfLevelCoversNoLouderPlace. Risk: a folder a row names covers the
// folders below it, so a row for a wide place silences a folder the pin keeps
// louder.
func TestARowOfLevelCoversNoLouderPlace(t *testing.T) {
	t.Parallel()
	rules := levelRules()[2:]
	line := func(is model.Loudness, in ...string) model.PinLevel {
		return model.PinLevel{For: "all", Is: is, In: in}
	}
	row := func(is model.Loudness, in ...string) project.Levelled {
		return project.Levelled{Rule: "go.names.1", Is: is, In: in}
	}
	for name, c := range map[string]struct {
		lines    []model.PinLevel
		packages []string
		want     []project.Levelled
		unsaid   []project.Levelled
	}{
		"the whole project": {lines: []model.PinLevel{line(model.LoudReport)}, packages: []string{"", "a"},
			want: []project.Levelled{row(model.LoudReport)}},
		"a folder": {lines: []model.PinLevel{line(model.LoudWarn, "a")}, packages: []string{"a", "b"},
			want: []project.Levelled{row(model.LoudWarn, "a")}},
		"a quieter folder below is said beside the wide row": {
			lines: []model.PinLevel{line(model.LoudWarn), line(model.LoudReport, "a")}, packages: []string{"a", "b"},
			want: []project.Levelled{row(model.LoudReport, "a"), row(model.LoudWarn)}},
		"a louder package is named apart": {
			lines: []model.PinLevel{line(model.LoudReport), line(model.LoudError, "a")}, packages: []string{"a", "b"},
			want: []project.Levelled{row(model.LoudReport, "b"), row(model.LoudError, "a")}},
		"a louder folder in a package leaves the package louder": {
			lines: []model.PinLevel{line(model.LoudReport), line(model.LoudWarn, "a/x")}, packages: []string{"a", "b"},
			want:   []project.Levelled{row(model.LoudReport, "b"), row(model.LoudWarn, "a/x")},
			unsaid: []project.Levelled{row(model.LoudReport, "a")}},
		"a folder with no line is louder than any": {
			lines: []model.PinLevel{line(model.LoudReport, "a")}, packages: []string{"a", "b"},
			want: []project.Levelled{row(model.LoudReport, "a")}},
	} {
		got, unsaid := project.LevelRows(c.lines, rules, "2026-01-01", c.packages)
		if !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(unsaid, c.unsaid) {
			t.Errorf("%s: rows %+v, unsaid %+v; want %+v and %+v", name, got, unsaid, c.want, c.unsaid)
		}
	}
}

// atTop is the root folder.
const atTop = ""

// TestARuleIsAsLoudAsItsRulebookHasItWhereNoLineSays. Risk: a level a rulebook
// set on its base's rule is dropped, or outweighs the project's own word.
func TestARuleIsAsLoudAsItsRulebookHasItWhereNoLineSays(t *testing.T) {
	t.Parallel()
	r := model.Rule{ID: "go.errors.1", Level: model.LoudWarn}
	app := []model.PinLevel{{For: "all", Is: model.LoudError, In: []string{"app"}}}
	for at, want := range map[string]model.Loudness{atTop: model.LoudWarn, "lib": model.LoudWarn, "app": model.LoudError} {
		if k, ok := project.LevelAt(app, r, "", at); !ok || k.Is != want {
			t.Errorf("at %q: %q, %v, want %q", at, k.Is, ok, want)
		}
	}
	rows, _ := project.LevelRows(nil, []model.Rule{r}, "", nil)
	if want := []project.Levelled{{Rule: r.ID, Is: model.LoudWarn}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("the rows with no line are %+v, want %+v", rows, want)
	}
}

// TestALineOfLevelThatSaysNothingIsRefusedByItsLine. Risk: a mistyped rule or
// subject is read past, and the person believes the rule is at the word written.
func TestALineOfLevelThatSaysNothingIsRefusedByItsLine(t *testing.T) {
	t.Parallel()
	fine := model.PinLevel{For: "subject:errors", Is: model.LoudWarn, In: []string{"a", "b"}, Until: "2026-02-01", Line: 3}
	for name, c := range map[string]struct {
		line model.PinLevel
		want string
	}{
		"an unknown rule":    {line: model.PinLevel{For: "rule:go.none.1", Is: model.LoudWarn}, want: "go.none.1"},
		"an unknown subject": {line: model.PinLevel{For: "subject:none", Is: model.LoudWarn}, want: "subject:none"},
	} {
		c.line.Line = 7
		got := project.LevelFaults([]model.PinLevel{fine, c.line}, levelRules())
		if len(got) != 1 || got[0].Line != 7 || !strings.Contains(got[0].String(), c.want) {
			t.Errorf("%s: %v, want one finding at line 7 that says %s", name, got, c.want)
		}
	}
	if got := project.LevelFaults([]model.PinLevel{fine, {For: "rule:go.old.1", Is: model.LoudError}, {For: "all", Is: model.LoudReport}, {For: "new", Is: model.LoudWarn}}, levelRules()); len(got) != 0 {
		t.Errorf("lines that say something are refused: %v", got)
	}
}

// TestALineForARulebookStandsBetweenASubjectAndAll. Risk: a line for one
// rulebook beats one that names the rule more narrowly, or quiets a rule that
// another rulebook has too.
func TestALineForARulebookStandsBetweenASubjectAndAll(t *testing.T) {
	t.Parallel()
	all := model.PinLevel{For: "all", Is: model.LoudError}
	ofGo := model.PinLevel{For: "book:go", Is: model.LoudReport}
	ofWeb := model.PinLevel{For: "book:web", Is: model.LoudWarn}
	subject := model.PinLevel{For: "subject:errors", Is: model.LoudWarn}
	own := levelRules()[0]
	own.Books = []string{"go"}
	shared := own
	shared.Books = []string{"go", "web"}
	alone := levelRules()[0]
	ours := levelRules()[0]
	ours.Own = true
	must := own
	must.Strength = model.Must
	for name, c := range map[string]struct {
		lines []model.PinLevel
		rule  model.Rule
		want  model.Loudness
	}{
		"a rulebook beats all":               {[]model.PinLevel{all, ofGo}, own, model.LoudReport},
		"a subject beats a rulebook":         {[]model.PinLevel{ofGo, subject}, own, model.LoudWarn},
		"another rulebook's line":            {[]model.PinLevel{ofWeb}, own, ""},
		"a rule of the one rulebook":         {[]model.PinLevel{ofGo}, alone, model.LoudReport},
		"own beside two rulebooks":           {[]model.PinLevel{all, ofGo}, ours, model.LoudError},
		"own beside one rulebook":            {[]model.PinLevel{ofGo}, ours, ""},
		"a must rule, as with all":           {[]model.PinLevel{ofGo}, must, model.LoudReport},
		"shared, one line":                   {[]model.PinLevel{ofGo}, shared, ""},
		"shared, one line beside all":        {[]model.PinLevel{all, ofGo}, shared, model.LoudError},
		"shared, both say":                   {[]model.PinLevel{ofGo, ofWeb}, shared, model.LoudWarn},
		"shared, both say and a subject too": {[]model.PinLevel{ofGo, ofWeb, subject}, shared, model.LoudWarn},
	} {
		got, held := project.LevelAt(c.lines, c.rule, "", "")
		if got.Is != c.want || held != (c.want != "") {
			t.Errorf("%s: %q, held %t, want %q", name, got.Is, held, c.want)
		}
	}
	packaged := model.PinLevel{For: "book:go", Is: model.LoudWarn, In: []string{"app"}, Package: "app"}
	for at, want := range map[string]model.Loudness{"app": model.LoudWarn, atTop: model.LoudError} {
		if got, _ := project.LevelAt([]model.PinLevel{all, packaged}, own, "", at); got.Is != want {
			t.Errorf("a package's line for a rulebook, in %q: %q, want %q", at, got.Is, want)
		}
	}
}
