package coreapi

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

func trialBook() model.Book {
	subject := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}}
	return model.Book{Rules: []model.Rule{
		{ID: "go.t.1", Status: model.Trial, Tags: subject, Books: []string{"go"}},
		{ID: "go.t.2", Status: model.Trial, Tags: subject, Books: []string{"go"}},
		{ID: "go.a.1", Status: model.Active, Books: []string{"go"}},
	}}
}

// trialPackages is two packages of a warning's severity, as a trial rule bound
// at error is handed over too: the mark alone makes it a warning.
func trialPackages(severity plugin.Severity) []plugin.BuildPackage {
	entry := func(key string, trial bool, rules ...string) plugin.BuildEntry {
		s := severity
		return plugin.BuildEntry{Key: key, Severity: &s, Trial: trial, Rules: rules}
	}
	return []plugin.BuildPackage{
		{Folder: "a", Entries: []plugin.BuildEntry{
			entry("one", true, "go.t.1"), entry("two", true, "go.t.1", "go.t.2"), entry("mixed", false, "go.a.1", "go.t.1"),
		}},
		{Folder: "b", Entries: []plugin.BuildEntry{entry("one", true, "go.t.1")}},
	}
}

func marks(packages []plugin.BuildPackage) []string {
	var out []string
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			mark := ""
			if e.Trial {
				mark = " trial"
			}
			out = append(out, fmt.Sprintf("%s %s %s%s", pkg.Folder, e.Key, *e.Severity, mark))
		}
	}
	return out
}

// TestOnlyALineThatNamesATrialRuleLiftsItsTrial. Risk: a rule the project
// names at error still only warns, or a line for all turns a project red on
// rules it never named.
func TestOnlyALineThatNamesATrialRuleLiftsItsTrial(t *testing.T) {
	t.Parallel()
	const day = "2027-01-01"
	line := func(names string, is model.Loudness, in ...string) model.PinLevel {
		return model.PinLevel{For: names, Is: is, In: in}
	}
	// what each entry is handed over as: a/one, a/two, a/mixed, b/one
	var (
		warns  = []string{"a one warning trial", "a two warning trial", "a mixed warning", "b one warning trial"}
		raised = []string{"a one error trial", "a two error trial", "a mixed error", "b one error trial"}
		lifted = []string{"a one error", "a two error", "a mixed error", "b one error"}
		inA    = []string{"a one error", "a two error", "a mixed error", "b one warning trial"}
		second = []string{"a one warning trial", "a two error", "a mixed warning", "b one warning trial"}
	)
	waiting := []model.LockWait{{Rule: "go.t.1"}}
	for name, c := range map[string]struct {
		levels []model.PinLevel
		waits  []model.LockWait
		want   []string
	}{
		"no line":             {want: warns},
		"the rule":            {levels: []model.PinLevel{line("rule:go.t.1", model.LoudError)}, want: lifted},
		"the other rule":      {levels: []model.PinLevel{line("rule:go.t.2", model.LoudError)}, want: second},
		"all":                 {levels: []model.PinLevel{line("all", model.LoudError)}, want: raised},
		"its book":            {levels: []model.PinLevel{line("book:go", model.LoudError)}, want: raised},
		"its subject":         {levels: []model.PinLevel{line("subject:errors", model.LoudError)}, want: raised},
		"the rule at warn":    {levels: []model.PinLevel{line("rule:go.t.1", model.LoudWarn), line("all", model.LoudError)}, want: []string{"a one warning trial", "a two error trial", "a mixed error", "b one warning trial"}},
		"in one folder":       {levels: []model.PinLevel{line("rule:go.t.1", model.LoudError, "a")}, want: inA},
		"until today":         {levels: []model.PinLevel{{For: "rule:go.t.1", Is: model.LoudError, Until: day}}, want: lifted},
		"ended":               {levels: []model.PinLevel{{For: "rule:go.t.1", Is: model.LoudError, Until: "2026-12-31"}}, want: warns},
		"new, where it waits": {levels: []model.PinLevel{line("new", model.LoudError)}, waits: waiting, want: []string{"a one error trial", "a two error trial", "a mixed error", "b one error trial"}},
	} {
		got, _, unsaid := levelled(trialBook(), ".", c.levels, c.waits, day, trialPackages(plugin.SeverityWarning))
		if !slices.Equal(marks(got), c.want) {
			t.Errorf("%s: %q, want %q", name, marks(got), c.want)
		}
		if unsaid != nil {
			t.Errorf("%s: unsaid %+v", name, unsaid)
		}
	}
}

// TestALiftThatAFolderInsideAPackageCannotHaveIsSaid. Risk: the line names a
// folder no entry is built for, and nothing says the rule still only warns.
func TestALiftThatAFolderInsideAPackageCannotHaveIsSaid(t *testing.T) {
	t.Parallel()
	named := model.PinLevel{For: "rule:go.t.1", Is: model.LoudError, In: []string{"a/x"}}
	want := []project.Levelled{{Rule: "go.t.1", Is: model.LoudError, In: []string{"a/x"}}}
	for name, levels := range map[string][]model.PinLevel{
		"alone":     {named},
		"under all": {named, {For: "all", Is: model.LoudError}},
	} {
		for _, severity := range []plugin.Severity{plugin.SeverityWarning, plugin.SeverityError} {
			_, _, unsaid := levelled(trialBook(), ".", levels, nil, "2027-01-01", trialPackages(severity))
			if !reflect.DeepEqual(unsaid, want) {
				t.Errorf("%s, bound at %s: unsaid %+v, want %+v", name, severity, unsaid, want)
			}
		}
	}
}
