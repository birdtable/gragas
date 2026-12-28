package coreapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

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
	row := func(say func(string) string) string {
		return say("a.yaml:3: tool rule is 800 in your line, and release 1.2.0 asks 400; take out line 3: \"max: 800\"")
	}
	for day, want := range map[string]string{
		"":           "a.yaml:3: tool rule is 800 in your line, and release 1.2.0 asks 400; kept for good",
		"2027-03-01": "a.yaml:3: tool rule is 800 in your line, and release 1.2.0 asks 400; kept to 2027-03-01",
	} {
		if got := coveredRow(row, day)(asIs); got != want {
			t.Errorf("kept to %q: %q, want %q", day, got, want)
		}
	}
	code := weakerRow("eslint", "1.2.0", plugin.CompareLine{File: "eslint.config.mjs", Rule: "max-lines"}, "")(asIs)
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
	if err := c.Keep(line, "", "", ""); err != nil {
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
	got := o.withKept(book, pinLeftOut(book, "app", pinned, "2027-01-01"))
	want := pinLeftOut(book, "app", slices.Concat(pinned, o.keep.added), "2027-01-01")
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
		w.leaveOpen(project.WeakLine{Rules: []model.RuleID{model.RuleID(at.rule)}},
			plugin.CompareLine{File: "own.yaml", Line: at.line, EndLine: at.line}, func(func(string) string) string { return at.rule })
	}
	if len(k.open) != 2 || !slices.Equal(k.open[0].Rules, []string{"a", "b"}) {
		t.Fatalf("asked about %+v", k.open)
	}
	c := &Change{question: k}
	if err := c.Keep(k.open[0], "", "", ""); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if line, open := c.StillOpen(k.open[1]); open {
		t.Errorf("asked again about %+v", line)
	}
}
