package tool

import "github.com/birdtable/gragas/internal/model/plugin"

// readyFix is the way on for a program no step found. A node package's program
// stands outside the project alone: its plugins and shared configs stay in it.
func readyFix(g grant) string {
	fix := "install " + g.id + " at a version inside " + g.versions + ", or name it under tool-paths in the settings file or in the tools file"
	place := g.at
	if g.script != nil {
		place = g.script.Manifest
	}
	pkg := plugin.PackageBelow(place)
	if pkg == "" {
		return fix
	}
	return "outside the project, install " + pkg + " alone: npm install --prefix <folder-outside-the-project>/" + g.id + " \"" + pkg + "@" + g.versions +
		"\"; name its program under tool-paths in the settings file or in the tools file. Its plugins and shared configs stay in the project"
}
