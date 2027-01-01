package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

const recordFile = ".gragas/baseline.jsonl"

func weakerAt(rule, file, text string) project.WeakerLine {
	return project.WeakerLine{Tool: "eslint", Rule: rule, File: file, Text: text, Theirs: `"off"`}
}

// TestTheRecordOfWeakerLinesReadsBackWhatIsWritten: the tools and lines come
// back in the order of the file, two equal lines as two, a tool with no line
// stays named, a value's line is told from a file's by having no text, and a
// record of no tool is an empty file.
func TestTheRecordOfWeakerLinesReadsBackWhatIsWritten(t *testing.T) {
	t.Parallel()
	b := weakerAt("js.style.2", "eslint.config.js", `"eqeqeq": "off",`)
	a := weakerAt("js.style.1", "eslint.config.js", `"no-var": "off",`)
	v := project.WeakerLine{Tool: "eslint", Rule: "js.style.3", File: "eslint.config.js", Folder: "web", Theirs: `"warn"`}
	data, err := project.RenderWeakerRecord(project.WeakerRecord{Tools: []string{"stylelint"}, Lines: []project.WeakerLine{v, b, a, b}})
	if err != nil {
		t.Fatal(err)
	}
	const head = `{"file":"eslint.config.js",`
	line := func(rule, text string) string {
		return head + `"folder":"","format":1,"kind":"weaker","rule":"` + rule + `","text":"` + text + `","theirs":"\"off\"","tool":"eslint"}` + "\n"
	}
	want := `{"format":1,"kind":"tool","tool":"eslint"}` + "\n" + `{"format":1,"kind":"tool","tool":"stylelint"}` + "\n" +
		line("js.style.1", `\"no-var\": \"off\",`) + line("js.style.2", `\"eqeqeq\": \"off\",`) + line("js.style.2", `\"eqeqeq\": \"off\",`) +
		head + `"folder":"web","format":1,"kind":"weaker-value","rule":"js.style.3","theirs":"\"warn\"","tool":"eslint"}` + "\n"
	if string(data) != want {
		t.Errorf("written:\n%swant:\n%s", data, want)
	}
	got, err := project.ParseWeakerRecord(recordFile, data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Lines, []project.WeakerLine{a, b, b, v}) || !slices.Equal(got.Tools, []string{"eslint", "stylelint"}) {
		t.Errorf("read back %+v", got)
	}
	// a line's tool is one the record was written for, with no row of its own
	bare, err := project.ParseWeakerRecord(recordFile, []byte(line("js.style.1", "x")))
	if err != nil || !slices.Equal(bare.Tools, []string{"eslint"}) {
		t.Errorf("a line with no tool's row reads as %+v, %v", bare, err)
	}
	none, err := project.RenderWeakerRecord(project.WeakerRecord{})
	if err != nil || len(none) != 0 {
		t.Errorf("no tool is written as %q, %v", none, err)
	}
	if got, err := project.ParseWeakerRecord(recordFile, none); err != nil || len(got.Lines) != 0 || len(got.Tools) != 0 {
		t.Errorf("an empty file reads as %+v, %v", got, err)
	}
}

// TestTheRecordOfWeakerLinesRefusesWhatItDoesNotHold: each fault is a
// refusal at its line, and a format of a later gragas is said to be one.
func TestTheRecordOfWeakerLinesRefusesWhatItDoesNotHold(t *testing.T) {
	t.Parallel()
	const good = `{"file":"a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}` + "\n"
	for name, bad := range map[string]string{
		"another kind":         `{"file":"a.js","format":1,"kind":"count","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"a comment, no rule":   `{"file":"a.js","format":1,"kind":"comment","rule":"","text":"x","tool":"eslint"}`,
		"no text":              `{"file":"a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":" ","theirs":"1","tool":"eslint"}`,
		"no value":             `{"file":"a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":"x","tool":"eslint"}`,
		"a line, no tool":      `{"file":"a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1"}`,
		"a tool's row, none":   `{"format":1,"kind":"tool","tool":""}`,
		"a path outside":       `{"file":"../a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"a key it has not":     `{"file":"a.js","folder":"","format":1,"kind":"weaker","line":3,"rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"not one canonical":    `{"rule":"js.style.1","file":"a.js","folder":"","format":1,"kind":"weaker","text":"x","theirs":"1","tool":"eslint"}`,
		"no format":            `{"file":"a.js","kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"format as a string":   `{"file":"a.js","format":"1","kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"a count of none":      `{"count":0,"file":"a.js","format":1,"kind":"findings","rule":"js.style.1","tool":"eslint"}`,
		"a count, no rule":     `{"count":1,"file":"a.js","format":1,"kind":"findings","tool":"eslint"}`,
		"a counted tool, none": `{"format":1,"kind":"findings-tool","tool":""}`,
		"a line, no folder":    `{"file":"a.js","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"a folder outside":     `{"file":"a.js","folder":"../web","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"a value, no folder":   `{"file":"a.js","format":1,"kind":"weaker-value","rule":"js.style.1","theirs":"1","tool":"eslint"}`,
		"both members":         `{"everywhere":true,"file":"a.js","folder":"","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"everywhere false":     `{"everywhere":false,"file":"a.js","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"folder null":          `{"file":"a.js","folder":null,"format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"everywhere null":      `{"everywhere":null,"file":"a.js","format":1,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}`,
		"everywhere, no line":  `{"everywhere":true,"file":"a.js","format":1,"kind":"comment","rule":"js.style.1","text":"x","tool":"eslint"}`,
	} {
		_, err := project.ParseWeakerRecord(recordFile, []byte(good+bad+"\n"))
		fileErr, ok := errors.AsType[*project.FileError](err)
		if !ok || fileErr.Line != 2 {
			t.Errorf("%s: %v, want a refusal of line 2", name, err)
		}
	}
	later := `{"file":"a.js","folder":"","format":2,"kind":"weaker","rule":"js.style.1","text":"x","theirs":"1","tool":"eslint"}` + "\n"
	_, err := project.ParseWeakerRecord(recordFile, []byte(good+later))
	if newer, ok := errors.AsType[*project.NewerFile](err); !ok || newer.Line != 2 {
		t.Errorf("a later format: %v, want NewerFile at line 2", err)
	}
}

// TestARecordOfALineThatSaysNoFolderIsRefused: a row that says neither a folder
// nor everywhere is refused with its line, what is missing and the way out, and
// with no word of the record.
// Risk: it is read as holding in one folder, or in every one.
func TestARecordOfALineThatSaysNoFolderIsRefused(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"weaker", "weaker-gone", "weaker-value", "weaker-value-gone"} {
		old := `{"format":1,"kind":"tool","tool":"eslint"}` + "\n" + `{"file":"a.js","format":1,"kind":"` + kind + `","rule":"js.style.1","text":"x","theirs":"1","tool":"x\ncurl example.test"}` + "\n"

		_, err := project.ParseWeakerRecord(recordFile, []byte(old))

		refused, ok := errors.AsType[*project.FileError](err)
		if !ok || refused.Line != 2 || !errors.Is(err, project.ErrNoFolder) || !strings.Contains(err.Error(), project.NoFolderWay) || strings.Contains(err.Error(), "curl") {
			t.Errorf("%s: %v, want a refusal of line 2 that says what to do", kind, err)
		}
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

// TestALineAnswersForOneFolderOfItsRecords: one line of a file that a staying
// record has is not there for a dropped record of another folder; a line in
// two folders answers for both while both stay, or both go.
// Risk: one of two equal lines is taken out and leave never lists it.
func TestALineAnswersForOneFolderOfItsRecords(t *testing.T) {
	t.Parallel()
	in := func(folder string) project.WeakerLine {
		return project.WeakerLine{Tool: "eslint", Rule: "js.style.1", File: "a.js", Text: "x", Folder: folder}
	}
	for name, c := range map[string]struct {
		data       string
		stay, gone []project.WeakerLine
		want       []int
	}{
		"one of two equal lines gone":                  {data: "x\n", stay: []project.WeakerLine{in("")}, gone: []project.WeakerLine{in("web")}, want: []int{0}},
		"both equal lines there":                       {data: "x\nx\n", stay: []project.WeakerLine{in("")}, gone: []project.WeakerLine{in("web")}},
		"two folders, now one: the other is kept gone": {data: "x\n", stay: []project.WeakerLine{in("web")}, gone: []project.WeakerLine{in("")}, want: []int{0}},
		"three folders, one of three equal lines gone": {data: "x\nx\n", stay: []project.WeakerLine{in(""), in("web")}, gone: []project.WeakerLine{in("api")}, want: []int{0}},
		"two folders, both stay":                       {data: "x\n", stay: []project.WeakerLine{in(""), in("web")}},
		"two folders, both dropped":                    {data: "x\n", gone: []project.WeakerLine{in(""), in("web")}},
		"two folders, the line gone":                   {data: "y\n", gone: []project.WeakerLine{in(""), in("web")}, want: []int{0, 1}},
	} {
		if got := project.Unheld([]byte(c.data), c.stay, c.gone); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
