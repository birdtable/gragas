package coreapi

// A tool whose configs are a project's is run on one by a command that names
// it, or that starts in its folder. A config of a folder below the project's,
// which the project's own config does not take in, and which no command is found
// to run, is judged and yet checked by nothing.

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ranBy is what the commands of the project's files run a tool on: the folders,
// from the root, and whether there is a command that could not be followed.
type ranBy struct {
	in      map[string]bool
	unknown bool
}

// unrun are the rows of the configs of tool, among configs, that the project's
// own config is not known to take in and that no command is found to run.
func (p pluginTools) unrun(tree port.Tree, l project.Loaded, tool string, configs []saidConfig, units []unit, tracked audit.TrackedFiles) []model.NotChecked {
	m := p.manifests[tool]
	program := runProgram(m)
	if !projectConfigs(m) || program == "" || len(p.commands) == 0 {
		return nil
	}
	top := l.Folder
	if top == "." {
		top = ""
	}
	repo, err := tree.FS(l.Root)
	if err != nil {
		return []model.NotChecked{{Msg: "which configs of " + tool + " a command runs was not checked: " + p.show(err.Error())}}
	}
	// a config that was looked for and is not there is named all the same
	there := func(file string) bool {
		_, err := fs.Stat(repo, file)
		return err == nil
	}
	roots, below := topAndBelow(configs, m.Config.Files, top, there)
	if len(below) == 0 {
		return nil
	}
	ran := ranOn(repo, l.Folder, program, p.commands, units)
	// a config at the top that was not read may take in any folder
	unread := len(roots) == 0 && slices.ContainsFunc(m.Config.Files, func(name string) bool {
		_, err := fs.Stat(repo, path.Join(".", top, name))
		return err == nil
	})
	var rows []model.NotChecked
	for _, dir := range slices.Sorted(maps.Keys(below)) {
		left, unsure := p.leftBelow(tool, roots, dir, tracked)
		within := strings.TrimPrefix(below[dir], top+"/")
		if !left && !unsure && !unread && len(roots) > 0 || ran.in[dir] || p.ci.runs(m, repo, l.Folder, within) {
			continue
		}
		file := p.show(below[dir])
		says := "no command was found that runs " + tool + " on " + file
		switch {
		case ran.unknown:
			says = "it is not known whether a command runs " + tool + " on " + file
		case !left && (unsure || unread):
			says += ", and it is not known whether the config at the project's top takes it in"
		}
		rows = append(rows, model.NotChecked{Msg: says})
	}
	return rows
}

// topAndBelow are the configs of names among configs that govern from the
// project's folder or above it, and the file of each folder under it that
// holds one, from the root. One that is not there is neither.
func topAndBelow(configs []saidConfig, names []string, top string, there func(string) bool) (roots []saidConfig, below map[string]string) {
	below = map[string]string{}
	for _, c := range configs {
		switch base := c.base(); {
		case !there(c.file) || !slices.ContainsFunc(names, func(name string) bool { return c.file == name || strings.HasSuffix(c.file, "/"+name) }):
		case base != top && (top == "" || strings.HasPrefix(base, top+"/")):
			below[base] = c.file
		default:
			roots = append(roots, c)
		}
	}
	return roots, below
}

// leftBelow says whether one of roots leaves out a source file below dir, and
// whether one may, since what it leaves out was not read whole.
func (p pluginTools) leftBelow(tool string, roots []saidConfig, dir string, tracked audit.TrackedFiles) (left, unsure bool) {
	for _, c := range p.asked(tool, roots, tracked) {
		for n, a := range c.away {
			r := c.reaches[n]
			switch {
			case r == nil:
				unsure = unsure || partly(a.except)
			case slices.ContainsFunc(r.files, func(f string) bool { return strings.HasPrefix(f, dir+"/") }):
				left = true
			case r.why != "":
				unsure = true
			}
		}
	}
	return left, unsure
}

// ranOn is what the commands of the files of places run program on.
func ranOn(repo fs.FS, folder, program string, places []string, units []unit) ranBy {
	files, whole := commandFiles(repo, folder, places, units)
	out := ranBy{in: map[string]bool{}, unknown: !whole}
	for _, file := range files {
		text, unread := readCommands(repo, file)
		out.unknown = out.unknown || unread
		for _, step := range stepsOf(file, text, program) {
			out.unknown = out.unknown || step.moved || step.build
			for _, dir := range step.dirs {
				out.in[dir] = true
			}
			from := append(slices.Clone(step.starts), ".", folder)
			for _, config := range step.configs {
				out.in[folderOfNamed(repo, from, config)] = true
			}
		}
	}
	return out
}
