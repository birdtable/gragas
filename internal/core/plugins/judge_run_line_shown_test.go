package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// hasAShownLine is the good manifest of a plugin that gives the line for its
// second file.
func hasAShownLine() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureRunLineShown}
	m.Wiring = &plugin.Wiring{RunLineShown: new("lintel --config {shown}")}
	return m
}

// shownTableLine is a line for the second file that runs the copy check holds.
const shownTableLine = "deps/{build}/.bin/lintel --table {table} --config {shown}"

// TestJudgeHoldsRunLineShownToItsFeature: wiring.run_line_shown and the feature
// run-line-shown are each held with the other, {shown} stands in that line once
// and in no other, and the line is held as run_line is.
// Risk: a person pastes a line that runs something else than the second file.
func TestJudgeHoldsRunLineShownToItsFeature(t *testing.T) {
	t.Parallel()
	m := hasAShownLine()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse run_line_shown: %v", err)
	}
	for name, line := range map[string]string{
		"a word of its own":    "lintel --config {shown}",
		"a part of a word":     "lintel --config={shown} {tool}",
		"the copy check holds": shownTableLine,
	} {
		m := hasAShownLine()
		m.Wiring.RunLineShown = &line
		m.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{}}
		if err := plugins.Judge(m); err != nil {
			t.Errorf("%s: Judge = %v, want nil", name, err)
		}
	}
	line := func(s string) func(*plugin.Tool) {
		return func(m *plugin.Tool) { m.Wiring.RunLineShown = &s }
	}
	const at = "/wiring/run_line_shown"
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
		"the member without the feature": {func(m *plugin.Tool) { m.Needs = []string{} }, at, "needs does not name run-line-shown"},
		"the feature without wiring":     {func(m *plugin.Tool) { m.Wiring = nil }, "/needs/0", "no wiring.run_line_shown"},
		"no {shown}":                     {line("lintel ."), at, "{shown} once"},
		"{shown} twice":                  {line("lintel {shown} {shown}"), at, "{shown} once"},
		"{shown} in a substitution":      {line("$(go tool {shown})"), at, "outside $( )"},
		"{shown} beside a substitution":  {line("$(go tool {tool} {shown}) {shown}"), at, "{shown} once"},
		"{shown} in run_line": {func(m *plugin.Tool) { m.Wiring.RunLine = new("$(go tool {shown})") },
			"/wiring/run_line", "only run_line_shown takes {shown}"},
		"{shown} in run_line_all": {func(m *plugin.Tool) {
			m.Wiring.RunLine, m.Wiring.RunLineAll = new("lintel --staged"), new("$(go tool {shown})")
		}, "/wiring/run_line_all", "only run_line_shown takes {shown}"},
		"{shown} in the line that records": {func(m *plugin.Tool) {
			m.Wiring.Baseline = &plugin.WiringBaseline{Command: new("$(go tool {shown})")}
		}, "/wiring/baseline/command", "only run_line_shown takes {shown}"},
		"{build} without {table}":    {line("lintel {build} {shown}"), at, "{build} stands only beside {table}"},
		"{table} and no locate":      {line(shownTableLine), at, "needs locate"},
		"{table} and a substitution": {line("$(go tool {tool}) {table} {shown}"), at, "takes no $( )"},
		"a quoted glob, no feature":  {line(`lintel --config {shown} "**/*.ts"`), "/wiring", "quoted-glob"},
	} {
		m := hasAShownLine()
		row.plant(&m)
		var me *plugins.ManifestError
		if err := plugins.Judge(m); !errors.As(err, &me) {
			t.Errorf("%s: Judge = %v, want a refusal", name, err)
		} else if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}

// TestJudgeBuildHoldsOneShownFileBesideRunLineShown: a plugin that gives the
// line for its second file answers one shown file at most.
// Risk: the line is filled with one of two files, and the other's rules are
// never run.
func TestJudgeBuildHoldsOneShownFileBesideRunLineShown(t *testing.T) {
	t.Parallel()
	with := hasAShownLine()
	with.Build = &plugin.ManifestBuild{Names: []string{"a", "b", "c"}}
	without := with
	without.Wiring = nil
	built := plugin.BuiltFile{Path: "a", Role: plugin.RoleBuilt}
	one := plugin.BuiltFile{Path: "b", Role: plugin.RoleShown}
	two := plugin.BuiltFile{Path: "c", Role: plugin.RoleShown}
	apart := plugin.BuiltFile{Path: "svc/c", Folder: "svc", Role: plugin.RoleShown}
	again := plugin.BuiltFile{Path: "svc/b", Folder: "svc", Role: plugin.RoleShown}
	for name, row := range map[string]struct {
		tool  plugin.Tool
		files []plugin.BuiltFile
		at    string
	}{
		"one":                     {with, []plugin.BuiltFile{built, one}, ""},
		"two":                     {with, []plugin.BuiltFile{one, built, two}, "/files/2/role"},
		"two in two folders":      {with, []plugin.BuiltFile{one, apart}, ""},
		"two in one folder below": {with, []plugin.BuiltFile{one, apart, again}, "/files/2/role"},
		"two, and no line for it": {without, []plugin.BuiltFile{one, two}, ""},
	} {
		err := plugins.JudgeBuild(row.tool, ".gragas/presets/lintel", []plugin.BuildPackage{{Folder: "svc"}}, plugin.BuildResponse{Files: row.files}, func(string) bool { return true })
		var ae *plugin.AnswerError
		switch {
		case row.at == "" && err != nil:
			t.Errorf("%s: %v, want nil", name, err)
		case row.at != "" && (!errors.As(err, &ae) || ae.Path != row.at):
			t.Errorf("%s: %v, want a refusal at %s", name, err, row.at)
		}
	}
}
