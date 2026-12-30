package coreapi

import (
	"slices"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// installPlace is where a tool's install line goes. A grant that names a place
// of its own below the project is of a tool whose install lands there, and a
// pinned find starts no program below the project: the words say so, and where
// to name one outside it. Any other tool is installed on the machine, and the
// short words are all it needs.
func installPlace(tool string, programs []modelplugin.Program, toolsFile string) string {
	below := slices.ContainsFunc(programs, func(p modelplugin.Program) bool { return p.At != nil || p.Script != nil })
	if !below {
		return "a shell, run once, to get " + tool
	}
	return "a shell in the project, run once, to get " + tool + " for your own runs. gragas starts no program below the project: " +
		"install one outside it too, and name it under tool-paths in the settings file or in " + toolsEntry(toolsFile)
}

// toolsEntry names the tools file, and where this machine has a path for it,
// says the path and what a person writes there.
func toolsEntry(file string) string {
	if file == "" {
		return "the tools file"
	}
	return "the tools file " + file + ", which starts with version: 1 and names it under tools as <tool>@<version>: <the program's path>"
}

// buildName is what {build} stands for in an extends line: the module of a go
// tool, or the package the release is published as. A release that was not
// read leaves words a person fills in.
func buildName(l *modelplugin.Locate, named func(modelplugin.LocateNpm) (string, error)) string {
	switch {
	case l != nil && l.GoTool != nil:
		return l.GoTool.Module
	case l != nil && l.Npm != nil && named != nil:
		if name, err := named(*l.Npm); err == nil {
			return name
		}
	}
	return "<the release's package>"
}
