package coreapi

// Where a line's file is, which rules its package holds, and what else in the
// repository may be the config that loads what is placed.

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// lineFile is a line's file from the repository's root, for a project in
// folder. A file is counted from the project's folder, but that of a package's
// own line is counted from the root already, as the package's folder is.
func lineFile(folder, file string) string {
	if folder != "" && folder != "." && strings.HasPrefix(file, folder+"/") {
		return file
	}
	return path.Join(folder, file)
}

// rulesByFolder are, by package folder, the rules of the entries a build was
// asked for there.
func rulesByFolder(packages []plugin.BuildPackage) map[string][]string {
	out := map[string][]string{}
	for _, p := range packages {
		var rules []string
		for _, e := range p.Entries {
			rules = append(rules, e.Rules...)
		}
		out[p.Folder] = rules
	}
	return out
}

// mustAt are the must rules of tool that the line l is to put in force, and
// whether there is anything to say of it. Where the build answered a line for
// every package, a line is its package's: one with no entry of the tool has
// nothing to load.
func (c *placedCheck) mustAt(tool string, l plugin.AddLine) ([]model.RuleID, bool) {
	_, must := c.rulesOf(tool)
	packages := c.ruled[tool]
	for folder := range packages {
		if !slices.ContainsFunc(c.lines[tool], func(o plugin.AddLine) bool { return o.Folder == folder }) {
			return must, true
		}
	}
	rules, ok := packages[l.Folder]
	if !ok {
		return must, true
	}
	held := slices.DeleteFunc(slices.Clone(must), func(id model.RuleID) bool { return !slices.Contains(rules, string(id)) })
	return held, len(rules) > 0
}

// elsewhere says why a config of tool that is not at file may still be loaded
// by one somewhere else, and nothing where no tracked file may be one. others,
// the configs beside file, were read already.
func (c *placedCheck) elsewhere(repo fs.FS, tool, file string, others []string) string {
	const unknown = "; whether another config of the tool loads it is not known, since the tracked files could not be listed"
	if c.tracked == nil {
		return unknown
	}
	tracked := c.tracked()
	if !tracked.Known {
		return unknown
	}
	names := []string{path.Base(file)}
	for _, s := range c.sources {
		if s.Tool == tool {
			names = append(names, s.Files...)
		}
	}
	for _, at := range tracked.Paths {
		// what gragas places is no config of the project's own
		if at == file || slices.Contains(others, at) || slices.Contains(strings.Split(at, "/"), ".gragas") || missing(repo, at) {
			continue
		}
		if slices.ContainsFunc(names, func(name string) bool { return namedLike(path.Base(at), path.Base(name)) }) {
			return "; " + plugin.Shown(at) + " may be a config of " + tool + " that loads it"
		}
	}
	return ""
}

// namedLike says whether base is the config name name, or has its stem and
// ending with something between, as tsconfig.build.json has of tsconfig.json.
func namedLike(base, name string) bool {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	return base == name || stem != "" && len(base) > len(name) && strings.HasPrefix(base, stem) && strings.HasSuffix(base, ext)
}
