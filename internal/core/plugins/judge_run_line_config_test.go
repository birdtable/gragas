package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// hasAConfigLine is the good manifest of a plugin that gives the line for one
// config of the project.
func hasAConfigLine() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureRunLineConfig}
	m.Extends, m.Delivery = true, plugin.DeliveryExtend
	m.Config = &plugin.ToolConfig{Files: []string{"lintel.json"}}
	m.Wiring = &plugin.Wiring{RunLine: new("lintel"), RunLineConfig: new("lintel -p {config}")}
	return m
}

// TestJudgeHoldsRunLineConfigToItsFeature: wiring.run_line_config and the
// feature run-line-config are each held with the other, the member only beside
// run_line and extends: true, and {config} stands in that line once, outside
// $( ), and in no other line.
// Risk: init prints, for each package, a line that runs no config or another's.
func TestJudgeHoldsRunLineConfigToItsFeature(t *testing.T) {
	t.Parallel()
	m := hasAConfigLine()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse run_line_config: %v", err)
	}
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	line := func(s string) func(*plugin.Tool) {
		return func(m *plugin.Tool) { m.Wiring.RunLineConfig = &s }
	}
	const at = "/wiring/run_line_config"
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
		"the member without the feature": {func(m *plugin.Tool) { m.Needs = []string{} }, at, "needs does not name run-line-config"},
		"the feature without the member": {func(m *plugin.Tool) { m.Wiring.RunLineConfig = nil }, "/needs/0", "no wiring.run_line_config"},
		"no {config}":                    {line("lintel ."), at, "{config} once"},
		"{config} twice":                 {line("lintel {config} {config}"), at, "{config} once"},
		"{config} in a substitution":     {line("$(go tool {config})"), at, "outside $( )"},
		"{config} in run_line": {func(m *plugin.Tool) { m.Wiring.RunLine = new("$(go tool {config})") },
			"/wiring/run_line", "only run_line_config takes {config}"},
		"{config} in run_line_all": {func(m *plugin.Tool) {
			m.Wiring.RunLine, m.Wiring.RunLineAll = new("lintel --staged"), new("$(go tool {config})")
		}, "/wiring/run_line_all", "only run_line_config takes {config}"},
		"{config} in the line that records": {func(m *plugin.Tool) {
			m.Wiring.Baseline = &plugin.WiringBaseline{Command: new("$(go tool {config})")}
		}, "/wiring/baseline/command", "only run_line_config takes {config}"},
		"no run_line":               {func(m *plugin.Tool) { m.Wiring.RunLine = nil }, at, "needs run_line"},
		"extends false":             {func(m *plugin.Tool) { m.Extends, m.Delivery = false, plugin.DeliveryNone }, at, "needs extends: true"},
		"{build}":                   {line("lintel $(go tool {build}) {config}"), at, "take {build} and {table}"},
		"{table}":                   {line("lintel $(go tool {table}) {config}"), at, "take {build} and {table}"},
		"a quoted glob, no feature": {line(`lintel -p {config} "**/*.ts"`), "/wiring", "quoted-glob"},
	} {
		m := hasAConfigLine()
		row.plant(&m)
		var me *plugins.ManifestError
		if err := plugins.Judge(m); !errors.As(err, &me) {
			t.Errorf("%s: Judge = %v, want a refusal", name, err)
		} else if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}

// TestJudgeHoldsRunLineShownBesideRunLineConfig: {shown} stands in no
// run_line_config.
// Risk: a line printed for a package names a file that was never built.
func TestJudgeHoldsRunLineShownBesideRunLineConfig(t *testing.T) {
	t.Parallel()
	m := hasAConfigLine()
	m.Wiring.RunLineConfig = new("lintel $(go tool {shown}) -p {config}")
	var me *plugins.ManifestError
	if err := plugins.Judge(m); !errors.As(err, &me) || me.Path != "/wiring/run_line_config" {
		t.Errorf("Judge = %v, want a refusal at /wiring/run_line_config", err)
	}
}
