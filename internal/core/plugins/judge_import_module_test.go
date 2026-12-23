package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// moduleImport is the good manifest with an npm locate and its import in the
// form module, the feature needed.
func moduleImport() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureImportModule}
	m.Baseline = nil
	from := "."
	m.ResolveFrom = &from
	m.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	m.Wiring = &plugin.Wiring{Import: &plugin.WiringImport{Form: plugin.WiringFormModule, Target: "{build}/presets/base.js"}}
	return m
}

// TestJudgeHoldsTheFormModule: an import in the form module names no key,
// targets a file below the located npm package and is held to the feature, and
// a setting is never of that form.
// Risk: a line printed for a person to paste into a program that imports
// something else than the release's build, or a plugin an older engine refuses
// without saying which feature it lacks.
func TestJudgeHoldsTheFormModule(t *testing.T) {
	t.Parallel()
	if err := plugins.Judge(moduleImport()); err != nil {
		t.Fatalf("the form module was refused: %v", err)
	}
	for name, row := range map[string]struct {
		change     func(*plugin.Tool)
		path, says string
	}{
		"no feature":                    {func(m *plugin.Tool) { m.Needs = []string{} }, "/wiring/import/form", "needs does not name import-module"},
		"feature with no module import": {func(m *plugin.Tool) { m.Wiring.Import.Form = plugin.WiringFormList }, "/needs/0", "no import is in the form module"},
		"a key":                         {func(m *plugin.Tool) { m.Wiring.Import.At = "/extends" }, "/wiring/import/at", "at is empty"},
		"no npm locate":                 {func(m *plugin.Tool) { m.Locate, m.ResolveFrom = nil, nil }, "/wiring/import/form", "locate names none"},
		"another package":               {func(m *plugin.Tool) { m.Wiring.Import.Target = "other/base.js" }, "/wiring/import/target", "{build}/"},
		"the package alone":             {func(m *plugin.Tool) { m.Wiring.Import.Target = "{build}" }, "/wiring/import/target", "{build}/"},
		"out of the package":            {func(m *plugin.Tool) { m.Wiring.Import.Target = "{build}/../other/base.js" }, "/wiring/import/target", "no step that is"},
		"the build twice":               {func(m *plugin.Tool) { m.Wiring.Import.Target = "{build}/{build}" }, "/wiring/import/target", "{build}/"},
		"a setting": {func(m *plugin.Tool) {
			m.Place = []string{"tool.json"}
			m.Setting = &plugin.Setting{At: &plugin.SettingAt{File: "tool.json", At: "/extends", Form: plugin.WiringFormModule}}
		}, "/setting/at/form", "an import alone"},
	} {
		m := moduleImport()
		row.change(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
