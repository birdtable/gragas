package coreapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAKeptLinesSkipIsAddedToThePinThePlanWrites: the pin the change writes
// anyway takes the skips, or else the one that is there does, before the other
// files; and the plan names each with its end.
func TestAKeptLinesSkipIsAddedToThePinThePlanWrites(t *testing.T) {
	t.Parallel()
	const pinFile = ".gragas/pin.json"
	pin := "{\n  \"rulebook\": \"team\",\n  \"version\": \"1.0.0\"\n}\n"
	w := porttest.NewWorld(t)
	root := w.Seed("own", map[string]string{pinFile: pin})
	k := &keeping{pin: pinFile, say: asIs, added: []model.Skip{
		{Rule: "size.file.1"},
		{Rule: "a", In: []string{"web"}, Reason: "split next", Until: "2027-03-01", Owner: "web-team"},
	}}
	for name, targets := range map[string][]model.Target{
		"the pin is there":   {{Path: "lock", Data: []byte("l")}},
		"the pin is planned": {{Path: pinFile, Data: []byte(pin)}, {Path: "lock", Data: []byte("l")}},
	} {
		got, err := k.written(w.Ports().Tree, root, targets)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != 2 || got[0].Path != pinFile || got[1].Path != "lock" ||
			!strings.Contains(string(got[0].Data), `"size.file.1"`) || !strings.Contains(string(got[0].Data), `"2027-03-01"`) {
			t.Errorf("%s: %+v, pin %s", name, got, got[0].Data)
		}
		if name == "the pin is there" && got[0].Before != digestOrNone([]byte(pin)) {
			t.Errorf("%s: before %q", name, got[0].Before)
		}
	}
	want := []string{
		"size.file.1: skipped for good, no reason given",
		`a: skipped in web to 2027-03-01, owner web-team: "split next"`,
	}
	if got := k.section(); len(got) != 1 || got[0].Title != "Lines you keep" || !slices.Equal(got[0].Lines, want) {
		t.Errorf("the plan names %+v, want %q", got, want)
	}
}

// TestACoveredLineSaysHowLongAndNothingToTakeOut, and a config that is code
// has a value and no line.
func TestACoveredLineSaysHowLongAndNothingToTakeOut(t *testing.T) {
	t.Parallel()
	// the project's own value holds the words the row's ending begins with
	line := plugin.CompareLine{File: "a.yaml", Rule: "rule", Line: 3, EndLine: 3, Theirs: canon.String("a; take b"), Ours: canon.String("400")}
	said := weakerSaid("tool", "1.2.0", line)
	head := said(asIs)
	if got := weakerRow(said, line, "max: 800")(asIs); !strings.HasPrefix(got, head+"; take out line 3: ") || !strings.Contains(head, "; take b") {
		t.Errorf("the row to take out: %q, over %q", got, head)
	}
	for name, c := range map[string]struct{ day, want string }{
		"kept for good": {"", head + "; kept for good"},
		"kept to a day": {"2027-03-01", head + "; kept to 2027-03-01"},
	} {
		if got := coveredRow(said, c.day)(asIs); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	inCode := plugin.CompareLine{File: "eslint.config.mjs", Rule: "max-lines"}
	code := weakerRow(weakerSaid("eslint", "1.2.0", inCode), inCode, "")(asIs)
	if strings.Contains(code, ":0") || !strings.Contains(code, "; take it out") {
		t.Errorf("a config that is code: %q", code)
	}
}

// Risk: keeping a line adds a second skip for a rule the pin already skips,
// and "for good" makes its dated one endless.
func TestKeepingALineLeavesARuleThePinSkipsAsItIs(t *testing.T) {
	t.Parallel()
	c := &Change{question: &keeping{today: "2027-01-01"}}
	line := OpenLine{
		line:     project.WeakLine{Rules: []model.RuleID{"a", "b"}},
		standing: []model.Skip{{Rule: "a", Reason: "split next", Until: "2027-03-01", Owner: "web-team"}},
	}
	if err := c.Keep(line, "", "r", ""); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if got := c.question.added; len(got) != 1 || got[0].Rule != "b" {
		t.Errorf("keep added %+v, want one skip, of rule b", got)
	}
}

// Risk: the plan builds with the pin as it is, places a rule the pin it writes
// leaves out, and the next check calls the files stale.
func TestTheSkipsAnsweredForAreLeftOutOfThePlansBuild(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	pinned := []model.Skip{{Rule: "c"}, {Rule: "a", In: []string{"web"}}}
	o := ownSettings{folder: "app", keep: &keeping{today: "2027-01-01", added: []model.Skip{{Rule: "b"}, {Rule: "a", In: []string{"api"}}}}}
	got := o.withKept(book, pinLeftOut(book, "app", nil, pinned, "2027-01-01"))
	want := pinLeftOut(book, "app", nil, slices.Concat(pinned, o.keep.added), "2027-01-01")
	if !reflect.DeepEqual(got, want) || len(got) != 4 {
		t.Errorf("the build leaves out %+v, and a check of the written pin %+v", got, want)
	}
}

// Risk: a line of two rules is asked about twice, or a second line of one rule
// is asked about after it was kept and its answer is dropped.
func TestTheRulesOfOneLineAreAskedTogetherAndAKeptRuleIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	k := &keeping{pin: "pin.json", say: asIs, today: "2027-01-01"}
	w := weakerLines{own: ownSettings{say: asIs, keep: k}}
	for _, at := range []struct {
		rule string
		line int
	}{{"a", 3}, {"b", 3}, {"a", 7}} {
		w.leaveOpen(project.WeakLine{Rules: []model.RuleID{model.RuleID(at.rule)}}, "standin",
			plugin.CompareLine{File: "own.yaml", Line: at.line, EndLine: at.line}, func(func(string) string) string { return at.rule })
	}
	if len(k.open) != 2 || !slices.Equal(k.open[0].Rules, []string{"a", "b"}) {
		t.Fatalf("asked about %+v", k.open)
	}
	c := &Change{question: k}
	if err := c.Keep(k.open[0], "", "r", ""); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if line, open := c.StillOpen(k.open[1]); open {
		t.Errorf("asked again about %+v", line)
	}
}

// Risk: two keys of one line behind one rule write the same skip twice, or two
// files whose names mask alike are asked about as one line.
func TestOneLinesRuleIsAskedOnceAndTwoFilesAreTwoLines(t *testing.T) {
	t.Parallel()
	mask := func(s string) string { return strings.ReplaceAll(s, "secret", "***") }
	k := &keeping{pin: "pin.json", say: mask, today: "2027-01-01"}
	w := weakerLines{own: ownSettings{say: mask, keep: k}}
	for _, file := range []string{"secret.yaml", "secret.yaml", "***.yaml"} {
		w.leaveOpen(project.WeakLine{Rules: []model.RuleID{"a"}}, "standin",
			plugin.CompareLine{File: file, Line: 3, EndLine: 3}, func(func(string) string) string { return "a" })
	}
	if len(k.open) != 2 || !slices.Equal(k.open[0].Rules, []string{"a"}) || len(k.open[0].line.Rules) != 1 {
		t.Errorf("asked about %+v", k.open)
	}
}

// Risk: a skip names a folder cut mid-name, or a line beside the project is
// asked about as one of the whole project.
func TestAWeakLinesFoldersAreNamedAsTheProjectNamesThem(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		project, folder string
		want            []string
	}{
		"its own":                   {"app", "app", []string{""}},
		"one above":                 {"apps/web", "apps", []string{""}},
		"one below":                 {"app", "app/x/y", []string{"x/y"}},
		"one beside":                {"app", "apple", []string{}},
		"below one beside":          {"app", "apple/x", []string{}},
		"the root of the whole one": {"", "apple/x", []string{"apple/x"}},
	} {
		line := plugin.CompareLine{Rule: "a", Folders: []string{c.folder}}
		got := lineAsked(line, c.project)
		if !slices.Equal(got.Folders, c.want) || (len(got.Rules) > 0) != (len(c.want) > 0) {
			t.Errorf("%s: asked as %+v, want folders %q", name, got, c.want)
		}
	}
}

// TestAKeptValueIsOfTheSettingTheLineGives: of a rule with two settings, a 3
// and b 5, a line that gives a another value keeps a's. Where a line of change
// or a waiting row gives a the value b has in the release, nothing is offered.
// Planted failure: the setting is found by its value in the release alone, so
// the value is offered for b, which the line never gives.
func TestAKeptValueIsOfTheSettingTheLineGives(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must}
	for key, value := range map[string]int64{"a": 3, "b": 5} {
		rule.Bindings = append(rule.Bindings, model.Binding{Tool: "standin", Target: model.TargetSource, Key: key,
			Value: value, Severity: model.SeverityError})
	}
	for name, row := range map[string]struct {
		changes []model.PinChange
		waits   []model.LockWait
		ours    int
		offered bool
	}{
		"the release's value": {ours: 3, offered: true},
		"a line of change gives the other": {ours: 3, offered: true,
			changes: []model.PinChange{{Rule: "base.errors.9", Tool: "standin", Key: "b", Value: int64(7), Reason: "r"}}},
		"a line of change gives a": {ours: 5,
			changes: []model.PinChange{{Rule: "base.errors.9", Tool: "standin", Key: "a", Value: int64(5), Reason: "r"}}},
		"a waits": {ours: 5,
			waits: []model.LockWait{{Rule: "base.errors.9", Tool: "standin", Target: model.TargetSource, Key: "a",
				Held: &model.LockSetting{Value: int64(5)}}}},
	} {
		w := weakerLines{own: ownSettings{keep: &keeping{today: "2026-12-31"}}, got: pinnedRelease{whole: model.Whole(model.Book{Rules: []model.Rule{rule}})}}
		w.l.Pin.Changes, w.l.Records.Lock = row.changes, &model.LockRecord{Waits: row.waits}
		kept := w.valueOf(project.WeakLine{Rules: []model.RuleID{rule.ID}, Folders: []string{""}}, "standin",
			plugin.CompareLine{Ours: canon.Int(row.ours), Theirs: canon.Int(9)})
		switch {
		case row.offered && (kept == nil || kept.line.Key != "a"):
			t.Errorf("%s: a is not offered: %+v", name, kept)
		case !row.offered && kept != nil:
			t.Errorf("%s: offered %+v", name, kept.line)
		}
	}
}
