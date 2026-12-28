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
	noted := map[string]bool{}
	for _, q := range got.Requires {
		if declared[q.Name] || noted[q.Name] {
			continue
		}
		noted[q.Name] = true
		install := o.installPluginLine(m, repo, q.Name)
		said := func(say func(string) string) string {
			note := "the file of " + say(m.Tool) + " needs the package " + say(q.Name) + ", for " + say(strings.Join(q.Rules, ", "))
			// a line with a name hidden in it runs nothing, so it is left out
			if install != "" && say(install) == install {
				note += ": install it by " + plugin.Shown(install)
			}
			return note
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
}

// installPluginLine is the line that installs the package name at the range
// m's manifest requires it at, as the project's package manager runs the
// manifest's words, "" where no line can be made. It is printed, never run.
func (o ownSettings) installPluginLine(m plugin.Tool, repo fs.FS, name string) string {
	if o.line == nil || o.noLines || repo == nil || m.Wiring == nil || len(m.Wiring.InstallPlugin) == 0 {
		return ""
	}
	at := slices.IndexFunc(m.Build.Requires, func(r plugin.RequiredPackage) bool { return r.Name == name })
	if at < 0 {
		return ""
	}
	holes := map[string]string{plugin.HoleName: name, plugin.HoleVersions: m.Build.Requires[at].Versions}
	var root fs.FS
	if o.folder != "" && o.folder != "." {
		root = repo
	}
	own, unsaid := packageManagerBelow(projectFolder(repo, o.folder), root).Install(m.Wiring.InstallPlugin)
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
	line, err := lineOrWords(o.line, words)
	if err != nil {
		return ""
	}
	return line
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
