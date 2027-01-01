package coreapi

// A tool whose configs are a project's, one a project, checks nothing of a
// package that none of them is at or above, so check names that package.

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// projectConfigs says whether m's configs are each a project's, and take the
// placed one in. A tool that takes no file in has the project's lines built into
// the placed one, which governs every package.
func projectConfigs(m plugin.Tool) bool {
	return m.Extends && m.Config != nil && m.Config.Project != nil && *m.Config.Project
}

// sayUngoverned writes the row of each of packages that no config of tool is at
// or above, configs being those of the packages' folders. A folder above one
// that is no package holds its config too, read or not. A config that a command
// of the project's names counts in its own folder, and where that is neither the
// root nor a package's, which packages it governs is not known: no row is
// written.
func (c *placedCheck) sayUngoverned(tool string, m plugin.Tool, configs []unitConfig, packages []plugin.BuildPackage) {
	configs = slices.Concat(configs, c.configsAbove(tool, packages))
	named, known := c.namedFolders(m, configs, packages)
	if !known {
		return
	}
	c.governed(tool, append(c.configFolders(tool, m.Locate, configs), named...), packages)
}

// sayUngovernedAlone is sayUngoverned for a tool that no config was found of in
// a package's folder, so that nothing was asked of its plugin.
func (c *placedCheck) sayUngovernedAlone(ctx context.Context, tool string, built []project.PlaceFile) error {
	req, _, err := c.compareRequest(ctx, tool, built, nil)
	if err != nil {
		c.unchecked(toolSaid(c.in.book, tool, "which packages have no config of "+tool+" was not checked: ", err.Error()))
		return notHeld(err)
	}
	c.sayUngoverned(tool, c.from.manifests[tool], nil, req.Packages)
	return nil
}

// sayNothingOwn is what check says of tool where the project keeps no file of
// its own for it: all is whether every config was looked for.
func (c *placedCheck) sayNothingOwn(ctx context.Context, tool string, built []project.PlaceFile, all bool) error {
	if all && len(c.from.linters[tool]) > 0 && projectConfigs(c.from.manifests[tool]) {
		return c.sayUngovernedAlone(ctx, tool, built)
	}
	c.sayNoConfig(tool, all)
	return nil
}

// configsAbove are the configs of tool in the folders above each of packages
// that are not a package's own.
func (c *placedCheck) configsAbove(tool string, packages []plugin.BuildPackage) []unitConfig {
	seen := map[string]bool{}
	for _, p := range packages {
		seen[p.Folder] = true
	}
	names := c.from.spellings(tool, c.from.linters[tool])
	var out []unitConfig
	for _, p := range packages {
		for at := p.Folder; at != ""; {
			at = parentOf(at)
			if seen[at] {
				continue
			}
			seen[at] = true
			for _, name := range c.diskNames(at, names) {
				data, there, why, err := readPlaced(c.tree, c.l.Root, path.Join(at, name))
				if unread := err != nil || why != ""; unread || there {
					out = append(out, unitConfig{dir: at, name: name, data: data, unread: unread})
				}
			}
		}
	}
	return out
}

// isProjectFlag says whether word hands a tool of projectConfigs the config of a
// project.
func isProjectFlag(word string) bool {
	return word == "-p" || word == "--project" || word == "-b" || word == "--build"
}

// namedFolders are the folders of the configs that commands in the files check
// looks at hand m's program and that are none of configs. It says false where
// one lies in no package's folder and not at the root, or where a file of
// commands was not read.
func (c *placedCheck) namedFolders(m plugin.Tool, configs []unitConfig, packages []plugin.BuildPackage) ([]configFolderOf, bool) {
	program := runProgram(m)
	if program == "" {
		return nil, true
	}
	repo, err := c.tree.FS(c.l.Root)
	if err != nil {
		return nil, false
	}
	found := map[string]bool{".": true}
	for _, f := range configs {
		found[path.Join(".", f.dir)], found[path.Join(f.dir, f.name)] = true, true
	}
	ofPackage := map[string]bool{".": true}
	for _, p := range packages {
		ofPackage[path.Join(".", p.Folder)] = true
	}
	files, whole := c.commandFiles(repo)
	var named []string
	for _, file := range files {
		text, unread := readCommands(repo, file)
		whole = whole && !unread
		named = append(named, namedByFlag(repo, stepsOf(file, text, program), c.l.Folder, found)...)
	}
	var out []configFolderOf
	for _, dir := range named {
		if !ofPackage[dir] {
			return nil, false
		}
		if dir == "." {
			dir = "" // the root, as a package says it
		}
		out = append(out, configFolderOf{dir: dir})
	}
	return out, whole
}

// namedByFlag are the folders of the configs that steps hand by a flag and that are
// none of found, folder being the project's.
func namedByFlag(repo fs.FS, steps []toolStep, folder string, found map[string]bool) []string {
	var out []string
	for _, step := range steps {
		from := append(slices.Clone(step.starts), ".", folder)
		for _, config := range step.configs {
			if !slices.ContainsFunc(from, func(dir string) bool { return found[path.Join(dir, config)] }) {
				out = append(out, folderOfNamed(repo, from, config))
			}
		}
	}
	return out
}

// runProgram is the name of the program m's run line runs, "" where it has none.
func runProgram(m plugin.Tool) string {
	if m.Wiring == nil || m.Wiring.RunLine == nil {
		return ""
	}
	if words := strings.Fields(*m.Wiring.RunLine); len(words) > 0 {
		return path.Base(words[0])
	}
	return ""
}

// commandFiles are the files that may hold a command of the project's, and
// whether every place of them was listed.
func (c *placedCheck) commandFiles(repo fs.FS) ([]string, bool) {
	return commandFiles(repo, c.l.Folder, c.lookedIn(), c.units)
}

// commandFiles are the files of places below the project's folder, and the
// package.json of each of units.
func commandFiles(repo fs.FS, folder string, places []string, units []unit) ([]string, bool) {
	files, unread := wiredFiles(repo, folder, places)
	for _, u := range units {
		files = append(files, path.Join(u.dir, npmScriptsFile))
	}
	return files, len(unread) == 0
}
