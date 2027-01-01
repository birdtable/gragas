package coreapi

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// severities is each package's entries as "folder key severity".
func severities(packages []plugin.BuildPackage) []string {
	var out []string
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			out = append(out, fmt.Sprintf("%s %s %s", pkg.Folder, e.Key, *e.Severity))
		}
	}
	return out
}

func levelPackages(severity plugin.Severity) []plugin.BuildPackage {
	entry := func(key string, rules ...string) plugin.BuildEntry {
		s := severity
		return plugin.BuildEntry{Key: key, Severity: &s, Rules: rules}
	}
	return []plugin.BuildPackage{
		{Folder: "svc/a", Entries: []plugin.BuildEntry{entry("one", "go.a.1"), entry("both", "go.a.1", "go.b.1")}},
		{Folder: "svc/b", Entries: []plugin.BuildEntry{entry("one", "go.a.1")}},
	}
}

// TestBuildIsHandedTheLevelsFromTheRepositoryRoot. Risk: a plugin is told of
// a folder counted from the project, and lowers nothing, or the wrong one.
func TestBuildIsHandedTheLevelsFromTheRepositoryRoot(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1"}, {ID: "go.b.1"}}}
	levels := []model.PinLevel{
		{For: "rule:go.a.1", Is: model.LoudReport, In: []string{"b"}},
		{For: "rule:go.b.1", Is: model.LoudWarn},
	}
	got, rows, unsaid := levelled(book, "svc", levelLines{written: levels, day: "2027-01-01"}, keptOut{}, levelPackages(plugin.SeverityError))
	want := []plugin.RuleLevel{
		{Rule: "go.a.1", Level: plugin.LevelWordReport, Folders: []string{"svc/b"}},
		{Rule: "go.b.1", Level: plugin.LevelWordWarn, Folders: []string{}},
	}
	if !reflect.DeepEqual(rows, want) || unsaid != nil {
		t.Errorf("rows %+v, unsaid %+v, want %+v", rows, unsaid, want)
	}
	if !slices.Equal(severities(got), severities(levelPackages(plugin.SeverityError))) {
		t.Errorf("report and warn changed a severity: %q", severities(got))
	}
}

// TestAnEntryAtErrorIsRaisedInItsPackageAlone. Risk: a rule the pin raised
// stays a warning, or is raised for packages the line does not cover.
func TestAnEntryAtErrorIsRaisedInItsPackageAlone(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1"}, {ID: "go.b.1"}}}
	levels := []model.PinLevel{{For: "rule:go.a.1", Is: model.LoudError, In: []string{"a"}}}
	packages := levelPackages(plugin.SeverityWarning)
	got, rows, unsaid := levelled(book, "svc", levelLines{written: levels, day: "2027-01-01"}, keptOut{}, packages)
	want := []string{"svc/a one error", "svc/a both error", "svc/b one warning"}
	if !slices.Equal(severities(got), want) || len(rows) != 0 || unsaid != nil {
		t.Errorf("entries %q, rows %+v, unsaid %+v, want %q", severities(got), rows, unsaid, want)
	}
	if *packages[0].Entries[0].Severity != plugin.SeverityWarning {
		t.Error("the packages handed in were changed")
	}
	// a folder inside a package has no entry of its own to raise
	levels[0].In = []string{"a/x"}
	_, _, unsaid = levelled(book, "svc", levelLines{written: levels, day: "2027-01-01"}, keptOut{}, packages)
	if want := []project.Levelled{{Rule: "go.a.1", Is: model.LoudError, In: []string{"a/x"}}}; !reflect.DeepEqual(unsaid, want) {
		t.Errorf("unsaid %+v, want %+v", unsaid, want)
	}
}

// TestCompareIsHandedTheEntriesAsDecided. Risk: a project whose file is what
// was built is called weaker or missing at every check.
func TestCompareIsHandedTheEntriesAsDecided(t *testing.T) {
	t.Parallel()
	rows := []plugin.RuleLevel{
		{Rule: "go.a.1", Level: plugin.LevelWordReport, Folders: []string{"svc/b"}},
		{Rule: "go.a.1", Level: plugin.LevelWordWarn, Folders: []string{"svc/a"}},
	}
	got := asDecided(levelPackages(plugin.SeverityError), rows)
	// svc/b's one rule is at report; "both" still carries a rule at error
	want := "svc/a one warning, svc/a both error"
	if strings.Join(severities(got), ", ") != want {
		t.Errorf("compare is handed %q, want %s", severities(got), want)
	}
}

// TestARuleWarnedBesideOneLeftOutIsComparedAsAWarning: an entry whose every
// rule still in force is at warn is handed to compare as a warning. Risk: the
// file that was built is called weaker at every check, for the severity of a
// rule the project keeps out.
func TestARuleWarnedBesideOneLeftOutIsComparedAsAWarning(t *testing.T) {
	t.Parallel()
	severity := plugin.SeverityError
	packages := []plugin.BuildPackage{{Entries: []plugin.BuildEntry{{Key: "two", Severity: &severity, Rules: []string{"go.t.1", "go.t.2"}}}}}
	got := asCompared(packages, []plugin.RuleLevel{{Rule: "go.t.2", Level: plugin.LevelWordWarn}}, []plugin.RuleLeftOut{{Rule: "go.t.1"}})
	if *got[0].Entries[0].Severity != plugin.SeverityWarning {
		t.Errorf("compare is handed %q, want a warning", severities(got))
	}
}
