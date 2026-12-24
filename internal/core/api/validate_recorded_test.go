package coreapi_test

import (
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// recordedRow is a rule at status whose binding a recorded run shows, with more in the binding.
func recordedRow(id, status, more string) string {
	return strings.Replace(rule(id, status, "gragas", "record-store-mutation-1"), "severity: error", more+"severity: error", 1)
}

// TestValidateNamesABindingWhoseJudgeIsNotThere: a rule in force names a judge of recorded runs that this gragas has.
// Risk: a release whose rule no run of any project can show.
func TestValidateNamesABindingWhoseJudgeIsNotThere(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, status, more, says string
	}{
		{"a judge there is", "active", "value: compare-write, ", ""},
		{"another name", "active", "value: compare-wrote, ", `names the judge "compare-wrote", which this gragas does not have`},
		{"another name on trial", "trial", "value: compare-wrote, ", `names the judge "compare-wrote", which this gragas does not have`},
		{"no name", "active", "", "names no judge"},
		{"a value that is no text", "active", "value: 3, ", "names no judge"},
		{"a listed name", "active", "value: zorbquux, ", "which this gragas does not have"},
		{"a proposed rule", "proposed", "value: compare-wrote, ", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l := projectOf(t, goRules(recordedRow("go.errors.1", c.status, c.more)), nil, "go")
			w.SeedOutside("/names", "zorbquux\n")
			v, err := coreapi.Validate(t.Context(), w.Ports(), l.Rulebook, "/names")
			if err != nil {
				t.Fatal(err)
			}
			var got []model.Finding
			for _, f := range v.Findings {
				if strings.Contains(f.Msg, "recorded run") {
					got = append(got, f)
				}
			}
			if c.says == "" {
				if len(got) != 0 {
					t.Errorf("findings = %+v, want none of a judge", got)
				}
				return
			}
			if len(got) != 1 || got[0].Entity != "go.errors.1" || !strings.Contains(got[0].Msg, c.says) || !strings.Contains(got[0].Fix, "compare-write, ") {
				t.Fatalf("findings = %+v, want one at the rule that says %q", got, c.says)
			}
			if strings.Contains(got[0].Msg, "zorbquux") {
				t.Errorf("the finding shows a listed name: %s", got[0].Msg)
			}
		})
	}
}

// TestAPresetIsTheSameWithARecordedBinding: the judge's name goes to no tool's preset.
// Risk: a tool is set by a value that is not its own.
func TestAPresetIsTheSameWithARecordedBinding(t *testing.T) {
	t.Parallel()
	written := func(rules string) string {
		w, root := presetBook(t, rules, nil)
		c, ref, err := coreapi.Preset(t.Context(), w.Ports(), changeAsk(root, "gragas preset"))
		if err != nil || ref != nil {
			t.Fatal(ref, err)
		}
		if out := c.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
		}
		files, err := w.Ports().Tree.FS(root)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := fs.WalkDir(files, "presets", func(name string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				out.WriteString(name + "\n" + read(t, w, root, name) + "\n")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	const bound = "        severity: error\n"
	with := strings.Replace(presetRulesActive(), bound, bound+"      - tool: gragas\n        target: config\n        key: record-store-mutation-1\n        value: compare-write\n"+bound, 1)
	if with == presetRulesActive() {
		t.Fatal("the book has no binding more")
	}
	got, want := written(with), written(presetRulesActive())
	if got != want || !strings.Contains(want, "standin.conf") {
		t.Errorf("the presets are\n%s\nwant\n%s", got, want)
	}
}
