package coreapi

// Where a line's file is and what it points at, where a line is served at all,
// which rules its package holds, and what else in the repository may be the
// config that loads what is placed.

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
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

// places says whether gragas places a file of tool at placed, or below it.
func (c *placedCheck) places(tool, placed string) bool {
	prefix := ""
	if belowRoot(c.l.Folder) {
		prefix = c.l.Folder + "/"
	}
	at, inside := strings.CutPrefix(placed, prefix)
	return inside && slices.ContainsFunc(c.built[tool], func(f project.PlaceFile) bool {
		return f.Path() == at || strings.HasPrefix(f.Path(), at+"/")
	})
}

// astray says that the line l points at placed, where gragas places no file of
// tool: a finding where the tool holds an active must rule, else a row.
func (c *placedCheck) astray(tool string, l plugin.AddLine, placed string) {
	file := lineFile(c.l.Folder, l.File)
	names, not := "the line asked for in "+file+" names ", ", where gragas places no file of "+tool
	if must, held := c.mustAt(tool, l); !held || len(must) == 0 {
		// a row is escaped as it is shown, so the target goes in as it is
		c.unchecked(tool + ": the rules placed for it may not be in force: " + names + placed + not)
		return
	}
	why := names + plugin.Shown(placed) + not
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateWiringMissing, "the config of "+tool, file, 0,
		tool+": the rules placed for it are not in force: "+why, "report it to the maintainer of the plugin of "+tool))
}

// belowRoot says whether a project in folder lies below its repository's root.
func belowRoot(folder string) bool { return folder != "" && folder != "." }

// unserved is the end of a build whose tool isn't served where the project
// lies: its build asks for a line in a config of the project's own, and the
// readers file does not say from which folder the tool counts.
type unserved struct{ why apply.NotReadyError }

func (u *unserved) Error() string { return u.why.Error() }

func (u *unserved) Unwrap() error { return &u.why }

// servedIn refuses lines, which the build of tool answered, for a project
// below its repository's root. init's root is the project's own folder, so
// where that lies is asked of the tree, for every command alike.
func (o ownSettings) servedIn(tool string, lines []plugin.AddLine) error {
	if len(lines) == 0 || o.folders[tool] != "" {
		return nil
	}
	above, err := o.above()
	if err != nil {
		return err
	}
	folder := path.Join(above, o.folder)
	if !belowRoot(folder) {
		return nil
	}
	why := o.say(tool) + " is not served yet for a project in a folder of its repository, as " + saidFolder(folder, o.say) +
		" is: its build asks for a line in the project's own config, which gragas cannot count from a folder"
	next := "there is no line to add for " + o.say(tool) + " in a folder yet: " + rootWay +
		". That starts anew there, so what a .gragas in this folder has decided is not carried over"
	return &unserved{apply.NotReadyError{Reason: why, Hint: next, Advice: true}}
}

// above is where gragas's root lies below its repository's, "" at the top.
func (o ownSettings) above() (string, error) {
	above, err := project.FolderBelow(o.tree, string(o.root))
	if err != nil {
		return "", &apply.NotReadyError{Reason: saidSentence("where the project lies in its repository cannot be told: "+err.Error(), o.say),
			Hint: "make the folders above the project readable", Advice: true}
	}
	if above == "." {
		return "", nil
	}
	return above, nil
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
			// bare: the row is escaped once, at the end
			return "; " + at + " may be a config of " + tool + " that loads it"
		}
	}
	return ""
}

// namedLike says whether base is the config name name, or has its stem and
// ending with something between, as app.build.json has of app.json.
func namedLike(base, name string) bool {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	return base == name || stem != "" && len(base) > len(name) && strings.HasPrefix(base, stem) && strings.HasSuffix(base, ext)
}
