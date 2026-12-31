package coreapi

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// versionLook is what check holds the installed tools' versions by.
type versionLook struct {
	units []unit
	// inUnit are the bindings in play of each unit, and gone the tools asked
	// for in none.
	inUnit [][]audit.Binding
	gone   map[string]bool
	// opened are the manifests of the project's plugins, by tool.
	opened map[string]plugin.Tool
	// found are the tools whose version this run read already.
	found   []model.StateTool
	pinPath string
	show    func(string) string
	// rulesOf is how many bindings of a tool are in play, and the must rules
	// among them that nothing clears for the whole project.
	rulesOf func(tool string) (int, []model.RuleID)
}

// versionChecks holds each tool of a rule in play to the versions its plugin
// serves, where the plugin says where the tool is installed (installed_at). The
// version is the name of a file or a folder of the project, and says no more
// than the project does: no program is run and no file is opened to learn it.
//
// A version the plugin serves is not mentioned. One it does not serve is said
// with the folder it was read from, and its tool is in outside, whose rules
// count as held by nobody. Where a must rule of the tool stands that nothing
// clears, it is a row that names the tool and ends the run not ready, since the
// project can end it; else it is a finding that ends nothing. One that is not
// known is a row with the path and the reason, but the tools nothing was found
// of are one row, and so are those whose plugin names no path and whose version
// the run did not read in another way. Those rows name no tool of their own, so
// none of them ends a run.
//
// A tool whose version the run read in another way is left out of the row of
// what was not found where nothing was found in all of its folders. Where it
// was found in some, the row stays with its count: look.found names a tool and
// no folder, so it cannot vouch for each one.
func versionChecks(tree port.Tree, root model.Root, look versionLook, out model.ProjectCheck) (_ model.ProjectCheck, outside []string) {
	installed := plugins.NewToolLocator(tree, root)
	var unnamed, absent []string
	for _, tool := range slices.Sorted(maps.Keys(look.opened)) {
		folders := look.foldersOf(tool)
		read := slices.ContainsFunc(look.found, func(t model.StateTool) bool { return t.Name == tool })
		switch {
		case len(folders) == 0:
			continue
		case len(look.opened[tool].InstalledAt) == 0:
			if !read {
				unnamed = append(unnamed, tool)
			}
			continue
		}
		var none int
		var bad bool
		if out, none, bad = look.heldIn(installed, tool, folders, out); bad {
			outside = append(outside, tool)
		}
		if none > 0 && (none < len(folders) || !read) {
			absent = append(absent, absentFrom(tool, none, len(folders)))
		}
	}
	if len(absent) > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "tool versions: not known for " + strings.Join(absent, ", ") + ": nothing was found where their plugins say a project has them installed"})
	}
	if len(unnamed) > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "tool versions: not checked for " + strings.Join(unnamed, ", ") + ": no plugin of theirs says where a project has the tool installed"})
	}
	return out, outside
}

// heldIn adds to out what is said of tool's version in each of folders, a text
// once. none counts the folders nothing was found in, and outside is whether one
// of them has a version the plugin does not serve.
func (look versionLook) heldIn(installed *plugins.ToolLocator, tool string, folders []string, out model.ProjectCheck) (_ model.ProjectCheck, none int, outside bool) {
	m, said := look.opened[tool], map[string]bool{}
	for _, folder := range folders {
		got, serves, err := installedServed(installed, folder, m)
		switch {
		case nothingFound(err):
			none++
		case err != nil:
			msg := tool + ": its version was not checked against the versions its plugin serves, " + m.ToolVersions + ": " + err.Error()
			if !said[msg] {
				out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: msg})
			}
			said[msg] = true
		case !serves:
			msg := tool + " " + got.Version + ", installed in the folder " + look.show(got.Folder) + ", is outside the versions its plugin serves, " + m.ToolVersions
			if !said[msg] {
				out = look.saysOutside(tool, got.Version, msg, out)
			}
			said[msg], outside = true, true
		}
	}
	return out, none, outside
}

// saysOutside adds to out what msg says of tool, installed at a version its
// plugin does not serve: a row that ends the run where a must rule stands on
// the tool, and else a finding that is only listed.
func (look versionLook) saysOutside(tool, version, msg string, out model.ProjectCheck) model.ProjectCheck {
	const orTake = " a version its plugin serves, or take a release of the plugin that serves "
	bindings, must := look.rulesOf(tool)
	if len(must) == 0 {
		out.Findings = append(out.Findings, gateFinding(model.GateUntestedVersion, "tool "+tool, look.pinPath, 0,
			"warning: "+msg+", so none of its rules counts as held", "run "+tool+" at"+orTake+version))
		return out
	}
	ids := make([]string, len(must))
	for i, id := range must {
		ids[i] = string(id)
	}
	out.Unread = alsoUnread(out.Unread, must)
	out.NotChecked = append(out.NotChecked, model.NotChecked{Tool: tool, Bindings: bindings, Cause: model.CauseVersion,
		Msg: msg + "; install" + orTake + version + "; not judged: " + strings.Join(ids, ", ")})
	return out
}

// absentFrom is tool, and in how many of its folders where that is not all.
func absentFrom(tool string, some, all int) string {
	if some == all {
		return tool
	}
	return fmt.Sprintf("%s (in %d of %d folders)", tool, some, all)
}

// nothingFound is whether err says that the project's folders were read and no
// name in them fits a path of the plugin's.
func nothingFound(err error) bool {
	var unknown *plugins.UnknownVersionError
	return errors.As(err, &unknown) && unknown.Matches == 0 && unknown.Err == nil
}

// foldersOf are the folders of the units with a rule of tool in play.
func (look versionLook) foldersOf(tool string) []string {
	if look.gone[tool] {
		return nil
	}
	var out []string
	for i, bs := range look.inUnit {
		if slices.ContainsFunc(bs, func(b audit.Binding) bool { return b.Tool == tool }) {
			out = append(out, dirOrDot(look.units[i].dir))
		}
	}
	return out
}

// installedServed is the tool of m as the folder has it installed, and whether m serves
// that version. An error says why that is not known.
func installedServed(installed *plugins.ToolLocator, folder string, m plugin.Tool) (plugins.InstalledTool, bool, error) {
	serves, err := link.ParseRange(m.ToolVersions)
	if err != nil {
		return plugins.InstalledTool{}, false, fmt.Errorf("read the versions the plugin serves: %w", err)
	}
	got, err := installed.Locate(folder, plugins.PlacesOf(m))
	if err != nil {
		return got, false, fmt.Errorf("by the project's folders, %w", err)
	}
	// a package manager may write 24.0 for 24.0.0: the two are one in semver's
	// order, and a range takes the whole form alone
	whole := got.Version
	for strings.Count(whole, ".") < 2 {
		whole += ".0"
	}
	in, err := link.InRange(serves, whole)
	if err != nil {
		return got, false, fmt.Errorf("hold %s to the versions the plugin serves: %w", got.Version, err)
	}
	return got, in, nil
}

// alsoUnread is unread with each of more that is not in it.
func alsoUnread(unread, more []model.RuleID) []model.RuleID {
	for _, id := range more {
		if !slices.Contains(unread, id) {
			unread = append(unread, id)
		}
	}
	return unread
}
