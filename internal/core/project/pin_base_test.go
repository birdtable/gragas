package project_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARulebooksLinesOnItsBase reads and applies the take, skip, level and
// change lines of a rulebook.json.
// Planted failures: a line that says what only a project's can, or names no
// rule of the base, is read; a base's rule is made quieter with no reason; a
// difference is left unsaid.
func TestARulebooksLinesOnItsBase(t *testing.T) {
	t.Parallel()
	base := func() []model.Rule {
		entry := func(key string, value int) []model.Binding {
			return []model.Binding{{Tool: "lint", Key: key, Value: value, Severity: "error", Rung: 1}}
		}
		return []model.Rule{
			{ID: "go.size.1", Bindings: entry("lines", 80)},
			{ID: "go.errors.1", Bindings: entry("wrap", 1)},
			{ID: "go.errors.2"},
			{ID: "go.names.1"},
		}
	}
	apply := func(lines string) ([]model.Rule, []project.BaseDifference, error) {
		data := `{"name":"company",` + lines + `}`
		l, err := project.ParseBaseLines(pinNames(t), "rulebook.json", []byte(data))
		if err != nil {
			return nil, nil, err
		}
		return project.OverBase("rulebook.json", l, base())
	}
	rules, diffs, err := apply(`"base":{"name":"acme","take":[{"rule":"go.size.1"},{"rule":"go.errors.1"},{"rule":"go.errors.2"}]},
"skip":[{"rule":"go.errors.2","reason":"ours differs"}],
"level":[{"for":"rule:go.errors.1","is":"warn","reason":"old code"}],
"change":[{"rule":"go.size.1","value":120,"reason":"long tables"}]`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rules {
		got = append(got, fmt.Sprintf("%s %v %q", r.ID, r.Bindings[0].Value, r.Level))
	}
	for _, d := range diffs {
		got = append(got, fmt.Sprintf("%s %s %v>%v %s", d.Kind, d.Rule, d.Was, d.Is, d.Reason))
	}
	want := []string{
		`go.size.1 120 ""`, `go.errors.1 1 "warn"`,
		"left_out go.errors.2 <nil>><nil> ours differs", "not_taken go.names.1 <nil>><nil> ",
		"value go.size.1 80>120 long tables", "level go.errors.1 >warn old code",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	const on = `"base":{"name":"acme"},`
	for name, c := range map[string]struct{ lines, says string }{
		"no base":          {`"skip":[{"rule":"go.names.1","reason":"r"}]`, "names no base"},
		"a folder":         {on + `"skip":[{"rule":"go.names.1","reason":"r","in":["a"]}]`, "take in out"},
		"an answer over":   {on + `"change":[{"rule":"go.names.1","value":1,"reason":"r","over":[{"book":"a","value":1},{"book":"b","value":2}]}]`, "take over out"},
		"a folder of take": {`"base":{"name":"acme","take":[{"rule":"go.names.1","in":["a"]}]}`, "take in out"},
		"a last day":       {on + `"level":[{"for":"all","is":"warn","reason":"r","until":"2030-01-01"}]`, "take until out"},
		"a new rule":       {on + `"level":[{"for":"new","is":"warn","reason":"r"}]`, "is for all, subject"},
		"a rulebook":       {on + `"level":[{"for":"book:acme","is":"warn","reason":"r"}]`, "is for all, subject"},
		"skip unsaid":      {on + `"skip":[{"rule":"go.names.1"}]`, "holds reason"},
		"skip of none":     {on + `"skip":[{"rule":"go.names.9","reason":"r"}]`, "holds no such rule"},
		"change of none":   {on + `"change":[{"rule":"go.names.9","value":1,"reason":"r"}]`, "holds no such rule"},
		"change left out": {on + `"skip":[{"rule":"go.size.1","reason":"r"}],"change":[{"rule":"go.size.1","value":1,"reason":"r"}]`,
			"the rulebook leaves go.size.1 out"},
		"quieter unsaid": {on + `"level":[{"for":"all","is":"report"}]`, "holds reason"},
	} {
		if _, _, err := apply(c.lines); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	if _, _, err := apply(on + `"level":[{"for":"all","is":"error"}]`); err != nil {
		t.Errorf("a stricter level without a reason: %v", err)
	}
}
