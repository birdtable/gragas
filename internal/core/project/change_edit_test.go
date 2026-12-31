package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const changedPin = `{
  "schema": 1,
  "change": [
    {"rule": "go.size.1", "value": 1, "reason": "first"},
    {"rule": "go.size.2", "value": 2, "was": 4, "reason": "second"},
    {"rule": "go.size.3", "value": 3, "reason": "third"}
  ]
}
`

// TestAnAnswerRewritesItsLineAlone: kept writes was, followed takes the line
// out, open writes was where it is not the old value, and
// change goes with its last line.
// Planted failure: the first followed line is taken out first, so the next
// place holds another line.
func TestAnAnswerRewritesItsLineAlone(t *testing.T) {
	t.Parallel()
	value := func(at int, rule, answer string, was any) project.ChangeValue {
		return project.ChangeValue{At: at, Line: model.PinChange{Rule: rule, Was: was}, Old: "3", New: "5", OldValue: int64(3), NewValue: int64(5), Answer: answer}
	}
	for name, c := range map[string]struct {
		values []project.ChangeValue
		has    []string
		lacks  []string
	}{
		"kept holds the new value":       {[]project.ChangeValue{value(1, "go.size.2", project.ValueKeep, int64(4))}, []string{`"was": 5, "reason": "second"`, `"value": 1, "reason": "first"`}, nil},
		"open holds the replaced value":  {[]project.ChangeValue{value(0, "go.size.1", "", nil)}, []string{`"was": 3`, `"was": 4`}, nil},
		"open leaves the old value":      {[]project.ChangeValue{value(1, "go.size.2", "", int64(3))}, []string{`"was": 4`}, []string{`"was": 3`}},
		"open mends a wrong was":         {[]project.ChangeValue{value(1, "go.size.2", "", int64(4))}, []string{`"was": 3`}, []string{`"was": 4`}},
		"followed takes its line out":    {[]project.ChangeValue{value(0, "go.size.1", project.ValueFollow, nil), value(1, "go.size.2", project.ValueKeep, int64(4))}, []string{`"was": 5`}, []string{"go.size.1"}},
		"two followed leave the third":   {[]project.ChangeValue{value(0, "go.size.1", project.ValueFollow, nil), value(1, "go.size.2", project.ValueFollow, nil)}, []string{"go.size.3"}, []string{"go.size.1", "go.size.2"}},
		"the last line takes change out": {[]project.ChangeValue{value(0, "go.size.1", project.ValueFollow, nil), value(1, "go.size.2", project.ValueFollow, nil), value(2, "go.size.3", project.ValueFollow, nil)}, []string{`"schema": 1`}, []string{"change"}},
	} {
		in := project.UpgradeInput{Values: c.values}
		got, err := project.EditChanges([]byte(changedPin), in.ChangeEdits())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, want := range c.has {
			if !strings.Contains(string(got), want) {
				t.Errorf("%s: want %s in %s", name, want, got)
			}
		}
		for _, not := range c.lacks {
			if strings.Contains(string(got), not) {
				t.Errorf("%s: want no %s in %s", name, not, got)
			}
		}
	}
	moved := project.UpgradeInput{Moved: []project.ChangeMove{{At: 0, Line: model.PinChange{Rule: "go.size.1"}, To: "go.new.1"}}}
	got, err := project.EditChanges([]byte(changedPin), moved.ChangeEdits())
	if err != nil || !strings.Contains(string(got), `{"rule": "go.new.1", "value": 1, "reason": "first"}`) {
		t.Errorf("a renumbered rule's line: %s %v", got, err)
	}
}
