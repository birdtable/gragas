package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeImportModule holds the form module: an import in it names no key of the
// config, so at is empty, and its target is a file below the build the engine
// locates as an npm package, since the printed line stands in a program. A
// setting is never of that form. The form and the feature import-module are
// held to each other.
func judgeImportModule(m plugin.Tool) error {
	if s := m.Setting; s != nil && s.At != nil && s.At.Form == plugin.WiringFormModule {
		return &ManifestError{Path: "/setting/at/form", Why: "module is a form of an import alone: a setting is a key of the config"}
	}
	held := ""
	if m.Wiring != nil && m.Wiring.Import != nil && m.Wiring.Import.Form == plugin.WiringFormModule {
		held = "/wiring/import"
		if err := judgeModuleTarget(m, held, plugin.PresetImport(*m.Wiring.Import)); err != nil {
			return err
		}
	}
	if m.Preset != nil {
		for i, x := range m.Preset.More {
			if x.Import == nil || x.Import.Form != plugin.WiringFormModule {
				continue
			}
			held = fmt.Sprintf("/preset/more/%d/import", i)
			if err := judgeModuleTarget(m, held, *x.Import); err != nil {
				return err
			}
		}
	}
	need := slices.Index(m.Needs, plugin.FeatureImportModule)
	switch {
	case held != "" && need < 0:
		return &ManifestError{Path: held + "/form", Why: fmt.Sprintf("the form is module and needs does not name %s, so an engine that does not know the form would not refuse the plugin by the feature's name", plugin.Shown(plugin.FeatureImportModule))}
	case held == "" && need >= 0:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and no import is in the form module: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureImportModule))}
	}
	return nil
}

// judgeModuleTarget holds the import at path, in the form module, to the
// located package.
func judgeModuleTarget(m plugin.Tool, path string, im plugin.PresetImport) error {
	if im.At != "" {
		return &ManifestError{Path: path + "/at", Why: "an import in the form module names no key of the config, so at is empty"}
	}
	if m.Locate == nil || m.Locate.Npm == nil {
		return &ManifestError{Path: path + "/form", Why: "the form module imports an npm package, and locate names none"}
	}
	below, ok := strings.CutPrefix(im.Target, "{"+plugin.HoleBuild+"}/")
	steps := strings.Split(below, "/")
	if !ok || strings.ContainsAny(below, "{}") || slices.ContainsFunc(steps, func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return &ManifestError{Path: path + "/target", Why: "the form module imports a file of the located package: {build}/ and then the file's path, with no step that is empty, . or .."}
	}
	return nil
}
