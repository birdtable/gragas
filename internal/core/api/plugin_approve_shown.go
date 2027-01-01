package coreapi

// What an approval shows of a manifest: how a run reaches past the bundle, what
// it runs, and each program it may start.

import (
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// linksShown is what an approval shows of how a run reaches past the bundle:
// the folder it links in, "" for none, and the tool's install words, empty
// for none. Plugin upgrade compares the two of the old and the new manifest.
func linksShown(m modelplugin.Tool) (resolveFrom string, install []string) {
	install = []string{}
	if m.ResolveFrom != nil {
		resolveFrom = modelplugin.Shown(*m.ResolveFrom)
	}
	if m.Wiring != nil {
		for _, w := range m.Wiring.Install {
			install = append(install, modelplugin.Shown(w))
		}
	}
	return resolveFrom, install
}

// goModuleShown is what an approval shows of wiring.go_module, "" where the
// plugin does not say that its tool needs a Go module.
func goModuleShown(m modelplugin.Tool) string {
	if !needsGoModule(m) {
		return ""
	}
	return "needed, as the plugin says"
}

// installedShown is where the manifest says a project's package manager puts the
// tool, a path each, nil for a manifest that does not say.
func installedShown(m modelplugin.Tool) []string {
	var paths []string
	for _, p := range m.InstalledAt {
		paths = append(paths, modelplugin.Shown(p))
	}
	return paths
}

// shownOr is what a screen shows of a member a manifest may not hold, "" for
// none.
func shownOr(s *string) string {
	if s == nil {
		return ""
	}
	return modelplugin.Shown(*s)
}

// runShown is the command of the tool's own that init prints for a hook, "" for none: the person approving reads it
// word for word, since they or their script put it into a hook.
func runShown(m modelplugin.Tool) string {
	text, err := runLine(m.Tool, m.Wiring)
	if err != nil {
		return modelplugin.Shown(*m.Wiring.RunLine)
	}
	return text
}

// runAllShown is the command for CI as runShown gives the hook's.
func runAllShown(m modelplugin.Tool) string {
	if m.Wiring == nil {
		return ""
	}
	return filledShown(m.Tool, m.Wiring.RunLineAll)
}

// shownLineShown is the command that runs the tool with the second file as an
// approval shows it, {shown} as written since no file is built yet.
func shownLineShown(m modelplugin.Tool) string {
	if m.Wiring == nil || m.Wiring.RunLineShown == nil {
		return ""
	}
	text, err := modelplugin.FillLine(*m.Wiring.RunLineShown, map[string]string{
		"tool": m.Tool, modelplugin.HoleShown: "{" + modelplugin.HoleShown + "}",
		modelplugin.HoleBuild: "{" + modelplugin.HoleBuild + "}", modelplugin.HoleTable: "{" + modelplugin.HoleTable + "}",
	})
	if err != nil {
		text = *m.Wiring.RunLineShown
	}
	return modelplugin.Shown(text)
}

// configLineShown is the command that runs the tool on one config below the
// project's root as an approval shows it, {config} as written since no project
// is read.
func configLineShown(m modelplugin.Tool) string {
	if m.Wiring == nil || m.Wiring.RunLineConfig == nil {
		return ""
	}
	text, err := modelplugin.FillLine(*m.Wiring.RunLineConfig, map[string]string{
		"tool": m.Tool, modelplugin.HoleConfig: "{" + modelplugin.HoleConfig + "}",
	})
	if err != nil {
		text = *m.Wiring.RunLineConfig
	}
	return modelplugin.Shown(text)
}

// baselineShown is how the tool starts on old code, "" for what the manifest
// does not give: the command, or the settings key and the value.
func baselineShown(m modelplugin.Tool) (command, at, value string) {
	if m.Wiring == nil || m.Wiring.Baseline == nil {
		return "", "", ""
	}
	b := m.Wiring.Baseline
	if s := b.Setting; s != nil {
		at, value = modelplugin.Shown(s.At), modelplugin.Shown(s.Value)
	}
	return filledShown(m.Tool, b.Command), at, value
}

// filledShown is line with the tool's name filled, as shown text; a line that
// does not fill is shown as written, so no word of it is kept from the person.
func filledShown(tool string, line *string) string {
	if line == nil {
		return ""
	}
	text, err := modelplugin.FillLine(*line, map[string]string{"tool": tool})
	if err != nil {
		text = *line
	}
	return modelplugin.Shown(text)
}

// grantOf is one program of a manifest as the screen shows it.
func grantOf(p modelplugin.Program) model.PluginGrant {
	var g model.PluginGrant
	var pattern *string
	switch {
	case p.Found != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.Found.ID, p.Found.Versions, p.Found.VersionArgv, p.Found.VersionPattern
		g.Where, g.WholeLine = "pinned", true
	case p.At != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.At.ID, p.At.Versions, p.At.VersionArgv, p.At.VersionPattern
		g.Where, g.Path, g.WholeLine = "path", modelplugin.Shown(p.At.Path), true
	case p.Script != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.Script.ID, p.Script.Versions, p.Script.VersionArgv, p.Script.VersionPattern
		g.Where = "script"
		g.Manifest, g.ScriptAt, g.Interpreter = modelplugin.Shown(p.Script.Manifest), modelplugin.Shown(p.Script.ScriptAt), modelplugin.Shown(p.Script.Interpreter)
	}
	g.ID, g.Versions = modelplugin.Shown(g.ID), modelplugin.Shown(g.Versions)
	argv := make([]string, len(g.VersionArgv))
	for i, a := range g.VersionArgv {
		argv[i] = modelplugin.Shown(a)
	}
	g.VersionArgv = argv
	if pattern != nil {
		g.VersionPattern = modelplugin.Shown(*pattern)
	}
	vars := p.CacheVars()
	g.CacheVars = make([]string, len(vars))
	for i, v := range vars {
		g.CacheVars[i] = modelplugin.Shown(v)
	}
	return g
}
