package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func TestEachSettingSourceIsOverTheOnesBeforeIt(t *testing.T) {
	t.Parallel()
	guard := func(v int) map[string]int { return map[string]int{model.SettingSizeGuard: v} }
	for _, c := range []struct {
		name                    string
		rulebook, project, flag map[string]int
		want                    model.Setting
	}{
		{"nothing sets it", nil, nil, nil, model.Setting{Value: 4000, From: model.FromDefault}},
		{"the rulebook over the default", guard(10), nil, nil, model.Setting{Value: 10, From: model.FromRulebook}},
		{"the project over the rulebook", guard(10), guard(20), nil, model.Setting{Value: 20, From: model.FromProject}},
		{"the flag over the project", guard(10), guard(20), guard(30), model.Setting{Value: 30, From: model.FromFlag}},
		{"a flag not given is unset", guard(10), nil, guard(0), model.Setting{Value: 10, From: model.FromRulebook}},
	} {
		got := project.ResolveSettings(c.rulebook, c.project, c.flag)
		if got.SizeGuard != c.want {
			t.Errorf("%s: the size guard is %+v, want %+v", c.name, got.SizeGuard, c.want)
		}
		if want := (model.Setting{Value: model.DefaultCopyThreshold, From: model.FromDefault}); got.CopyThreshold != want {
			t.Errorf("%s: the copy threshold is %+v, want %+v", c.name, got.CopyThreshold, want)
		}
	}
}

func TestAProjectSettingsFileThatCannotBeHeldIsAFinding(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, file string
		values     int
		findings   []string
	}{
		{"both settings", `{"copy_threshold_rows":10,"size_guard_tokens":2000}` + "\n", 2, nil},
		{"an empty file", "", 0, nil},
		{"an unknown setting", `{"size_gaurd_tokens":2000,"size_guard_tokens":2000}`, 1, []string{`names the setting "size_gaurd_tokens", and there is none of that name: the settings are copy_threshold_rows, size_guard_tokens`}},
		{"a value below 1", `{"size_guard_tokens":0}`, 0, []string{"size_guard_tokens is not a whole number of 1 or more"}},
		{"a value that is not whole", `{"size_guard_tokens":1.5}`, 0, []string{"size_guard_tokens is not a whole number of 1 or more"}},
		{"a value that is text", `{"size_guard_tokens":"9"}`, 0, []string{"size_guard_tokens is not a whole number of 1 or more"}},
		{"a second line", `{"size_guard_tokens":9}` + "\n" + `{"size_guard_tokens":8}` + "\n", 0, []string{"holds a second line: the settings are one JSON object on one line"}},
		{"no JSON", "size_guard_tokens: 9\n", 0, []string{"is not one JSON object on one line"}},
	} {
		values, unknown, refused := project.ReadSettings([]byte(c.file))
		var msgs []string
		for _, f := range append(unknown, refused...) {
			msgs = append(msgs, f.Msg)
		}
		if len(values) != c.values || !slices.Equal(msgs, c.findings) {
			t.Errorf("%s: %d values and findings %q, want %d and %q", c.name, len(values), msgs, c.values, c.findings)
		}
	}
}

// boundary: maxSetting
// boundary: maxSettingsLine
func TestTheSettingsFileIsReadUpToItsCaps(t *testing.T) {
	t.Parallel()
	line := func(n int) string {
		return `{"size_guard_tokens":9` + strings.Repeat(" ", n-len(`{"size_guard_tokens":9}`)) + "}\n"
	}
	for _, c := range []struct {
		name, file    string
		held, refused int
	}{
		{"the largest value", `{"size_guard_tokens":2147483647}`, 1, 0},
		{"a value past the largest", `{"size_guard_tokens":2147483648}`, 0, 1},
		{"the longest line", line(64 << 10), 1, 0},
		{"a line a byte longer", line(64<<10 + 1), 0, 1},
	} {
		values, _, refused := project.ReadSettings([]byte(c.file))
		if len(values) != c.held || len(refused) != c.refused {
			t.Errorf("%s: %d held and %d refused, want %d and %d", c.name, len(values), len(refused), c.held, c.refused)
		}
	}
}
