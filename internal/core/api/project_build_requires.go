package coreapi

import (
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// noteRequires adds to to's notes each package got, the build answer of m's
// tool, needs and no package.json of the project declares, with the line that
// installs it where the manifest has one. The name and the range of the line
// are the approved manifest's: nothing of an answer is in a line a person is
// told to run.
func (o ownSettings) noteRequires(m plugin.Tool, units []unit, got plugin.BuildResponse, to *toPlace) {
	if len(got.Requires) == 0 {
		return
	}
	var repo fs.FS
	// a folder that cannot be opened declares nothing, and each package is noted
	if opened, err := o.tree.FS(o.root); err == nil {
		repo = opened
	}
	folders := []string{".", o.folder}
	for _, u := range units {
		folders = append(folders, u.dir)
	}
	declared := declaredPackages(repo, folders)
	// one note for each package, for the rules of all its rows
	var names []string
	rules := map[string][]string{}
	for _, q := range got.Requires {
		if declared[q.Name] {
			continue
		}
		if _, ok := rules[q.Name]; !ok {
			names = append(names, q.Name)
		}
		rules[q.Name] = append(rules[q.Name], q.Rules...)
	}
	for _, name := range names {
		slices.Sort(rules[name])
		needed := strings.Join(slices.Compact(rules[name]), ", ")
		install, versions := o.installPluginLine(m, repo, name), requiredVersions(m, name)
		said := func(say func(string) string) string {
			note := "the file of " + say(m.Tool) + " needs the package " + say(name) + ", for " + say(needed)
			// a line with a name hidden in it runs nothing, so it is left out
			switch {
			case install != "" && say(install) == install:
				note += ": " + plugin.Shown(install)
			case versions != "":
				note += ", at the versions " + plugin.Shown(say(versions))
			}
			return note
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
}

// requiredVersions is the range m's manifest requires the package name at, ""
// where it requires none.
func requiredVersions(m plugin.Tool, name string) string {
	if m.Build == nil {
		return ""
	}
	at := slices.IndexFunc(m.Build.Requires, func(r plugin.RequiredPackage) bool { return r.Name == name })
	if at < 0 {
		return ""
	}
	return m.Build.Requires[at].Versions
}

// installPluginLine says how the package name is installed at the range m's
// manifest requires it at, as the project's package manager runs the
// manifest's words: a line, or words where the shell takes no line, and ""
// where neither can be made. It is printed, never run.
func (o ownSettings) installPluginLine(m plugin.Tool, repo fs.FS, name string) string {
	if o.line == nil || o.noLines || repo == nil || m.Wiring == nil || len(m.Wiring.InstallPlugin) == 0 {
		return ""
	}
	versions := requiredVersions(m, name)
	if versions == "" {
		return ""
	}
	holes := map[string]string{plugin.HoleName: name, plugin.HoleVersions: versions}
	var root fs.FS
	if o.folder != "" && o.folder != "." {
		root = repo
	}
	manager := packageManagerBelow(projectFolder(repo, o.folder), root)
	asked := m.Wiring.InstallPlugin
	if o.peersWaived {
		asked = withPeersWaived(asked, manager)
	}
	own, unsaid := manager.Install(asked)
	if unsaid != "" {
		return ""
	}
	words := make([]string, len(own))
	for i, w := range own {
		filled, err := plugin.Fill(w, holes)
		if err != nil {
			return ""
		}
		words[i] = filled
	}
	if AddressTyped(words) != "" {
		return ""
	}
	line, err := o.line(words)
	if err == nil {
		return "install it by " + line
	}
	if line, err = lineOrWords(o.line, words); err != nil {
		return ""
	}
	return "to install it, " + line
}

// declaredPackages are the names a package.json of folders, each from repo's
// root, declares as a dependency or a development one. A file that cannot be
// read declares nothing.
func declaredPackages(repo fs.FS, folders []string) map[string]bool {
	out := map[string]bool{}
	if repo == nil {
		return out
	}
	for _, folder := range folders {
		data, err := readCapped(repo, path.Join(folder, "package.json"))
		if err != nil {
			continue
		}
		var pkg struct {
			Dependencies    map[string]json.RawMessage `json:"dependencies"`
			DevDependencies map[string]json.RawMessage `json:"devDependencies"`
		}
		if json.Unmarshal([]byte(data), &pkg) != nil {
			continue
		}
		for _, held := range []map[string]json.RawMessage{pkg.Dependencies, pkg.DevDependencies} {
			for name := range held {
				out[name] = true
			}
		}
	}
	return out
}
