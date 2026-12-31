package project_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func oldRow(rule, path string, n int) model.BaselineRow {
	return model.BaselineRow{Count: n, Path: path, Rule: rule, Tool: "lint"}
}

func TestTheRecordOfOldFindingsIsReadBackInItsOrder(t *testing.T) {
	t.Parallel()
	data, err := project.RenderWeakerRecord(project.WeakerRecord{Findings: []model.BaselineRow{oldRow("b.1", "a.go", 1), oldRow("a.1", "z.go", 2), oldRow("a.1", "a.go", 3)}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ParseBaseline("baseline.jsonl", data)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "z.go", 2), oldRow("b.1", "a.go", 1)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
	// the tool's own line, and then its counts
	line := strings.Split(string(data), "\n")[1]
	for why, bad := range map[string]string{
		"twice":                     line + "\n" + line + "\n",
		"no count":                  strings.Replace(line, `"count":3`, `"count":0`, 1) + "\n",
		"a path out of the project": strings.Replace(line, `"a.go"`, `"../a.go"`, 1) + "\n",
		"an unknown member":         strings.Replace(line, `"count":3`, `"count":3,"more":1`, 1) + "\n",
		"a newer format":            strings.Replace(line, `"format":1`, `"format":2`, 1) + "\n",
	} {
		if _, err := project.ParseBaseline("baseline.jsonl", []byte(bad)); err == nil {
			t.Errorf("%s is read", why)
		}
	}
}

func TestACountOnlyGoesDownWithoutAFlag(t *testing.T) {
	t.Parallel()
	have := []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "b.go", 2)}
	other := model.BaselineRow{Count: 9, Path: "a.go", Rule: "a.1", Tool: "other"}
	have = append(have, other)
	for _, c := range []struct {
		name  string
		found []model.BaselineRow
		how   project.Recording
		grown int
		fewer int
	}{
		{"the same", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "b.go", 2)}, project.Recording{}, 0, 0},
		{"one more", []model.BaselineRow{oldRow("a.1", "a.go", 4), oldRow("a.1", "b.go", 2)}, project.Recording{}, 1, 0},
		{"one more, with both flags", []model.BaselineRow{oldRow("a.1", "a.go", 4), oldRow("a.1", "b.go", 2)}, project.Recording{NewRules: true, Moved: true}, 1, 0},
		{"fewer, and a file clean", []model.BaselineRow{oldRow("a.1", "a.go", 1)}, project.Recording{}, 0, 4},
		{"a new rule", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "b.go", 2), oldRow("c.1", "a.go", 1)}, project.Recording{}, 1, 0},
		{"a new rule, asked for", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "b.go", 2), oldRow("c.1", "a.go", 1)}, project.Recording{NewRules: true}, 0, 0},
		{"a moved file", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "c.go", 2)}, project.Recording{}, 1, 2},
		{"a moved file, asked for", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "c.go", 2)}, project.Recording{Moved: true}, 0, 2},
		{"a new file, none gone", []model.BaselineRow{oldRow("a.1", "a.go", 3), oldRow("a.1", "b.go", 2), oldRow("a.1", "c.go", 1)}, project.Recording{Moved: true}, 1, 0},
	} {
		got := project.CountReport(have, c.found, "lint", c.how)
		if len(got.Grown) != c.grown || got.Fewer != c.fewer {
			t.Errorf("%s: %d grown and %d fewer, want %d and %d", c.name, len(got.Grown), got.Fewer, c.grown, c.fewer)
		}
		if c.grown > 0 && !reflect.DeepEqual(got.Next, have) {
			t.Errorf("%s: a refused report changes the record to %v", c.name, got.Next)
		}
		if c.grown == 0 && !slices.Contains(got.Next, other) {
			t.Errorf("%s: another tool's row is gone: %v", c.name, got.Next)
		}
	}
}
