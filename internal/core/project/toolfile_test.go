package project_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// byRule is the shape of a file -> rule -> {count} file, as JSON.
func byRule() plugin.ToolBaseline {
	return plugin.ToolBaseline{Format: plugin.BaselineFormatJSON, Each: []string{"*", "*"}, Count: []string{"count"}}
}

// listed is the shape of a list of entries under two keys, as YAML, each
// entry one finding or the number of them its count says.
func listed(count ...string) plugin.ToolBaseline {
	return plugin.ToolBaseline{Format: plugin.BaselineFormatYAML, Each: []string{"parameters", "ignoreErrors", "*"}, Count: count}
}

// TestCountToolFileCountsAsTheAdapterSays: each shape an adapter can name
// counts its entries, by their count where one is named and 1 each where
// none is; a file with no entries, and an empty yaml document, count 0.
func TestCountToolFileCountsAsTheAdapterSays(t *testing.T) {
	t.Parallel()
	yamlList := "parameters:\n  ignoreErrors:\n    - message: a\n      count: 2\n    - message: b\n      count: 5\n"
	for name, row := range map[string]struct {
		how  plugin.ToolBaseline
		data string
		want int
	}{
		"a count under each rule of each file": {byRule(), `{"src/a.js":{"no-unused-vars":{"count":2},"eqeqeq":{"count":1}},"src/b.js":{"no-undef":{"count":3}}}`, 6},
		"a whole count spelt with a point":     {byRule(), `{"a.js":{"r":{"count":2.0}}}`, 2},
		"a count of 0":                         {byRule(), `{"a.js":{"r":{"count":0}}}`, 0},
		"no file":                              {byRule(), `{}`, 0},
		"a file with no rule":                  {byRule(), `{"a.js":{}}`, 0},
		"a list, by count":                     {listed("count"), yamlList, 7},
		"a list, 1 each":                       {listed(), yamlList, 2},
		"an empty list":                        {listed(), "parameters:\n  ignoreErrors: []\n", 0},
		"an empty yaml document":               {listed(), "", 0},
		"the items of a json list":             {plugin.ToolBaseline{Format: plugin.BaselineFormatJSON, Each: []string{"*"}}, `[{"a":1},{"b":2},3]`, 3},
	} {
		got, err := project.CountToolFile("tool.baseline", []byte(row.data), row.how)
		if err != nil || got != row.want {
			t.Errorf("%s: CountToolFile = %d, %v; want %d", name, got, err, row.want)
		}
	}
}

// TestCountToolFileRefusesWhatItCannotCount: a file read one way of two, a
// step that finds no member or a value of another shape, and a count that is
// not a whole number of 0 or more each give no count and an error that
// names the file and says what failed.
// Risk: a tool's baseline file that two readers count two ways, or that the
// adapter's shape does not fit, is counted low, and a baseline that grew
// reads as one that did not.
func TestCountToolFileRefusesWhatItCannotCount(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		how        plugin.ToolBaseline
		data, says string
	}{
		"a json key written twice": {byRule(), `{"a.js":{"r":{"count":1}},"a.js":{"r":{"count":9}}}`, "duplicate key at byte"},
		"a yaml key written twice": {listed(), "parameters:\n  ignoreErrors: []\n  ignoreErrors:\n    - a\n    - b\n", "ignoreErrors"},
		"a yaml alias":             {listed(), "x: &e\n  - a\nparameters:\n  ignoreErrors: *e\n", "line"},
		"yaml as json":             {byRule(), "a.js:\n  r:\n    count: 1\n", "read as json"},
		"no member a key names":    {listed(), "parameters: {}\n", "each step 1 (ignoreErrors), at /parameters: the mapping has no member ignoreErrors"},
		"* over a text":            {listed(), "parameters:\n  ignoreErrors: none\n", "each step 2 (*), at /parameters/ignoreErrors: * steps into a mapping or a list, and this is a text"},
		"* over null":              {listed(), "parameters:\n  ignoreErrors:\n", "this is null"},
		"a key over a list":        {listed(), "parameters:\n  - ignoreErrors\n", "a key steps into a mapping, and this is a list"},
		"a json null root":         {byRule(), `null`, "at the root"},
		"a count that is no whole": {byRule(), `{"a.js":{"r":{"count":1.5}}}`, "the count of the entry at /a.js/r: a count is a whole number, and this is a number that is not whole"},
		"a negative count":         {byRule(), `{"a.js":{"r":{"count":-1}}}`, "from 0 to"},
		"a count in a text":        {byRule(), `{"a.js":{"r":{"count":"3"}}}`, "this is a text"},
		"no count member":          {byRule(), `{"a.js":{"r":{"n":3}}}`, "count key count: the mapping has no member count"},
		"a count of true":          {byRule(), `{"a.js":{"r":{"count":true}}}`, "true or false"},
	} {
		got, err := project.CountToolFile("tool.baseline", []byte(row.data), row.how)
		if !errors.Is(err, project.ErrNotCounted) || got != 0 {
			t.Errorf("%s: CountToolFile = %d, %v; want 0 and a refusal", name, got, err)
			continue
		}
		if !strings.Contains(err.Error(), "tool.baseline") || !strings.Contains(err.Error(), row.says) {
			t.Errorf("%s: the refusal does not name the file and say %q: %v", name, row.says, err)
		}
	}
}

// TestCountToolFileShowsAFilesKeyEscaped: a key the file holds is shown in
// the pointer of a refusal quoted, so a terminal escape in it reaches no
// terminal as one, and a / in it reads as no step.
func TestCountToolFileShowsAFilesKeyEscaped(t *testing.T) {
	t.Parallel()
	_, err := project.CountToolFile("tool.baseline", []byte("{\"a\\u001b[31m/b\":{\"r\":{}}}"), byRule())
	if err == nil {
		t.Fatal("CountToolFile counted an entry with no count")
	}
	if strings.ContainsRune(err.Error(), '\x1b') || !strings.Contains(err.Error(), `/"a\x1b[31m/b"/r`) {
		t.Errorf("the key is not shown quoted: %q", err)
	}
}

// TestCountToolFileHoldsItsCaps: a count of maxToolCount, alone or as a sum,
// is counted, and one more is refused; a file of MaxToolFile bytes is read,
// and one byte more is refused before it is parsed.
//
// boundary: maxToolCount (2147483647 is counted, 2147483648 is refused)
// boundary: MaxToolFile (8 MiB is read, 8 MiB and a byte is refused)
func TestCountToolFileHoldsItsCaps(t *testing.T) {
	t.Parallel()
	if project.MaxToolCount != 2147483647 || project.MaxToolFile != 8388608 {
		t.Errorf("the caps are %d and %d bytes, want 2147483647 and 8388608: a cap only narrows", project.MaxToolCount, project.MaxToolFile)
	}
	most := project.MaxToolCount
	one := func(n int) string { return `{"a.js":{"r":{"count":` + strconv.Itoa(n) + `}}}` }
	two := func(a, b int) string {
		return `{"a.js":{"r":{"count":` + strconv.Itoa(a) + `}},"b.js":{"r":{"count":` + strconv.Itoa(b) + `}}}`
	}
	padded := func(n int) string { return "[" + strings.Repeat(" ", n-2) + "]" }
	each := plugin.ToolBaseline{Format: plugin.BaselineFormatJSON, Each: []string{"*"}}
	for name, row := range map[string]struct {
		how     plugin.ToolBaseline
		data    string
		want    int
		refused bool
	}{
		"one count at the cap":     {byRule(), one(most), most, false},
		"one count past the cap":   {byRule(), one(most + 1), 0, true},
		"a sum at the cap":         {byRule(), two(most-1, 1), most, false},
		"a sum past the cap":       {byRule(), two(most, 1), 0, true},
		"a file at the cap":        {each, padded(project.MaxToolFile), 0, false},
		"a file a byte past it":    {each, padded(project.MaxToolFile + 1), 0, true},
		"a file a byte under it":   {each, padded(project.MaxToolFile - 1), 0, false},
		"a count a unit under cap": {byRule(), one(most - 1), most - 1, false},
	} {
		got, err := project.CountToolFile("tool.baseline", []byte(row.data), row.how)
		switch {
		case row.refused && (!errors.Is(err, project.ErrNotCounted) || got != 0):
			t.Errorf("%s: CountToolFile = %d, %v; want a refusal", name, got, err)
		case !row.refused && (err != nil || got != row.want):
			t.Errorf("%s: CountToolFile = %d, %v; want %d", name, got, err, row.want)
		}
	}
}
