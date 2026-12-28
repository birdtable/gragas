package project_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

const recordFile = ".gragas/baseline.jsonl"

func weakerAt(rule, file, text string) project.WeakerLine {
	return project.WeakerLine{Rule: rule, File: file, Text: text}
}

// TestTheRecordOfWeakerLinesReadsBackWhatIsWritten: the lines come back in
// the order of the file, two equal ones as two, and a record of no line is an
// empty file.
func TestTheRecordOfWeakerLinesReadsBackWhatIsWritten(t *testing.T) {
	t.Parallel()
	b := weakerAt("js.style.2", "eslint.config.js", `"eqeqeq": "off",`)
	a := weakerAt("js.style.1", "eslint.config.js", `"no-var": "off",`)
	data, err := project.RenderWeakerRecord([]project.WeakerLine{b, a, b})
	if err != nil {
		t.Fatal(err)
	}
	const line = `{"file":"eslint.config.js","format":1,"kind":"weaker","rule":`
	want := line + `"js.style.1","text":"\"no-var\": \"off\","}` + "\n" +
		line + `"js.style.2","text":"\"eqeqeq\": \"off\","}` + "\n" +
		line + `"js.style.2","text":"\"eqeqeq\": \"off\","}` + "\n"
	if string(data) != want {
		t.Errorf("written:\n%swant:\n%s", data, want)
	}
	got, err := project.ParseWeakerRecord(recordFile, data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []project.WeakerLine{a, b, b}) {
		t.Errorf("read back %+v", got)
	}
	none, err := project.RenderWeakerRecord(nil)
	if err != nil || len(none) != 0 {
		t.Errorf("no line is written as %q, %v", none, err)
	}
	if got, err := project.ParseWeakerRecord(recordFile, none); err != nil || len(got) != 0 {
		t.Errorf("an empty file reads as %+v, %v", got, err)
	}
}

// TestTheRecordOfWeakerLinesRefusesWhatItDoesNotHold: each fault is a
// refusal at its line, and a format of a later gragas is said to be one.
func TestTheRecordOfWeakerLinesRefusesWhatItDoesNotHold(t *testing.T) {
	t.Parallel()
	const good = `{"file":"a.js","format":1,"kind":"weaker","rule":"js.style.1","text":"x"}` + "\n"
	for name, bad := range map[string]string{
		"another kind":       `{"file":"a.js","format":1,"kind":"count","rule":"js.style.1","text":"x"}`,
		"no rule":            `{"file":"a.js","format":1,"kind":"weaker","rule":"","text":"x"}`,
		"no text":            `{"file":"a.js","format":1,"kind":"weaker","rule":"js.style.1","text":" "}`,
		"a path outside":     `{"file":"../a.js","format":1,"kind":"weaker","rule":"js.style.1","text":"x"}`,
		"a key it has not":   `{"file":"a.js","format":1,"kind":"weaker","line":3,"rule":"js.style.1","text":"x"}`,
		"not one canonical":  `{"rule":"js.style.1","file":"a.js","format":1,"kind":"weaker","text":"x"}`,
		"no format":          `{"file":"a.js","kind":"weaker","rule":"js.style.1","text":"x"}`,
		"format as a string": `{"file":"a.js","format":"1","kind":"weaker","rule":"js.style.1","text":"x"}`,
	} {
		_, err := project.ParseWeakerRecord(recordFile, []byte(good+bad+"\n"))
		fileErr, ok := errors.AsType[*project.FileError](err)
		if !ok || fileErr.Line != 2 {
			t.Errorf("%s: %v, want a refusal of line 2", name, err)
		}
	}
	later := `{"file":"a.js","format":2,"kind":"weaker","rule":"js.style.1","text":"x"}` + "\n"
	_, err := project.ParseWeakerRecord(recordFile, []byte(good+later))
	if newer, ok := errors.AsType[*project.NewerFile](err); !ok || newer.Line != 2 {
		t.Errorf("a later format: %v, want NewerFile at line 2", err)
	}
}

// TestARecordedWeakerLineIsTheSameWhereverItStands: a line is matched by its
// rule, file and text, one record for one line; what has no record is new, and
// a record with no line is gone.
func TestARecordedWeakerLineIsTheSameWhereverItStands(t *testing.T) {
	t.Parallel()
	a, b := weakerAt("js.style.1", "a.js", "x"), weakerAt("js.style.2", "a.js", "y")
	for name, row := range map[string]struct {
		record, now, gone []project.WeakerLine
		unrecorded        []int
	}{
		"moved":              {record: []project.WeakerLine{a, b}, now: []project.WeakerLine{b, a}},
		"one record, twice":  {record: []project.WeakerLine{a}, now: []project.WeakerLine{a, a}, unrecorded: []int{1}},
		"taken out":          {record: []project.WeakerLine{a, b}, now: []project.WeakerLine{b}, gone: []project.WeakerLine{a}},
		"text changed":       {record: []project.WeakerLine{a}, now: []project.WeakerLine{weakerAt("js.style.1", "a.js", "z")}, unrecorded: []int{0}, gone: []project.WeakerLine{a}},
		"another file":       {record: []project.WeakerLine{a}, now: []project.WeakerLine{weakerAt("js.style.1", "b.js", "x")}, unrecorded: []int{0}, gone: []project.WeakerLine{a}},
		"nothing recorded":   {now: []project.WeakerLine{a}, unrecorded: []int{0}},
		"nothing weaker now": {record: []project.WeakerLine{a}, gone: []project.WeakerLine{a}},
	} {
		unrecorded, gone := project.MatchWeaker(row.record, row.now)
		if !slices.Equal(unrecorded, row.unrecorded) || !slices.Equal(gone, row.gone) {
			t.Errorf("%s: unrecorded %v, gone %+v; want %v and %+v", name, unrecorded, gone, row.unrecorded, row.gone)
		}
	}
}
