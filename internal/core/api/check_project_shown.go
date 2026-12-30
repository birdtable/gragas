package coreapi

import (
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// shellReads says that c may not stand in a path of a printed line: a shell
// splits at it or reads it as a sign.
func shellReads(c rune) bool {
	return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("@._/:+-", c)
}

// filledShownLine is m's line that runs the tool with the file at shown, "" with
// why where there is no line to print.
func filledShownLine(tool string, m modelplugin.Tool, shown string, from runWords) (line, why string) {
	if m.Wiring == nil || m.Wiring.RunLineShown == nil {
		return "", "its plugin gives no line that runs " + tool + " with it"
	}
	if strings.ContainsFunc(shown, shellReads) {
		return "", "its name holds a character a shell reads, so no line is printed with it"
	}
	holes := map[string]string{"tool": tool, modelplugin.HoleShown: shown}
	if strings.Contains(*m.Wiring.RunLineShown, "{"+modelplugin.HoleTable+"}") {
		if m.Locate == nil || m.Locate.Npm == nil || from.Package == nil || from.Table == "" {
			return "", "the release has no package or table to fill its line with"
		}
		name, err := from.Package(*m.Locate.Npm)
		if err != nil {
			return "", modelplugin.Shown(err.Error())
		}
		holes[modelplugin.HoleBuild], holes[modelplugin.HoleTable] = name, from.Table
	}
	text, err := modelplugin.FillLine(*m.Wiring.RunLineShown, holes)
	if err != nil {
		return "", "its line could not be filled: " + modelplugin.Shown(err.Error())
	}
	return modelplugin.Shown(text), ""
}

// cantReport is the not_done word of a plugin that can't put a rule at report.
const cantReport = "level-report"

// runShown says, for each second file the build of tool answered, the line that
// runs the tool with it, or that its rules are not checked and why. A rule of
// undone that the plugin can't put at report is not checked at report.
func (c *placedCheck) runShown(tool string, shown []project.PlaceFile, undone []modelplugin.NotDone) {
	for _, n := range undone {
		if n.What == cantReport {
			c.unchecked(modelplugin.Shown(n.Rule) + " is not checked at report by " + tool + inFolders(n.Folders, modelplugin.Shown) + ": " + modelplugin.Shown(n.Why))
		}
	}
	for _, f := range shown {
		var from runWords
		if c.read != nil {
			from = atRelease(c.tree, "", c.read).words().saying(c.say)
		}
		line, why := filledShownLine(tool, c.from.manifests[tool], f.Path(), from)
		at := path.Join(c.l.Folder, f.Path())
		if line == "" {
			c.unchecked("the rules of " + modelplugin.Shown(at) + " are not checked: " + why)
			continue
		}
		if c.l.Folder != "" {
			line = "in " + modelplugin.Shown(c.l.Folder) + ": " + line
		}
		c.out.RunShown = append(c.out.RunShown, tool+": "+line)
	}
}
