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
func installPlace(tool string, programs []modelplugin.Program) string {
	below := slices.ContainsFunc(programs, func(p modelplugin.Program) bool { return p.At != nil || p.Script != nil })
	if !below {
		return "a shell, run once, to get " + tool
	}
	return "a shell in the project, run once, to get " + tool + " for your own runs. gragas starts no program below the project: " +
		"install one outside it too, and name it under tool-paths in the settings file or in the tools file"
}
