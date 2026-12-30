// The programs a CI job's steps install, as the tools file names them.

package coreapi

import (
	"path"
	"slices"
	"strings"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// takeProgram installs what check starts of tool outside the checkout, at the
// version the manifest's install words pin, and names it for the tools file.
// The package and the place below its folder are the grant's, as outsideLines
// takes them.
func (c *ciFill) takeProgram(tool string, m modelplugin.Tool) {
	if m.Wiring == nil || len(m.Wiring.Install) < 3 {
		return
	}
	// the runner's own go, which its setup step puts there and no line installs:
	// check takes it from the tools file too
	for _, p := range m.Programs {
		if p.Found != nil && p.Found.ID == "go" {
			c.name("go", "$(go env GOVERSION | cut -c3-)", "$(command -v go)")
		}
	}
	switch words := m.Wiring.Install; {
	case words[0] == "go" && words[1] == "install":
		c.takeGoProgram(m.Programs, words[len(words)-1])
	case words[0] == managerNPM && (words[1] == "install" || words[1] == "i"):
		c.takeNodeProgram(tool, m.Programs, words)
	}
}

// takeGoProgram names the program go install puts below GOPATH, which its
// module's path ends with, but for a major version's step.
func (c *ciFill) takeGoProgram(programs []modelplugin.Program, word string) {
	module, version, ok := strings.Cut(word, "@v")
	name := path.Base(module)
	if major, isMajor := strings.CutPrefix(name, "v"); isMajor && strings.Trim(major, "0123456789") == "" {
		name = path.Base(path.Dir(module))
	}
	for _, p := range programs {
		id := ""
		switch {
		case p.At != nil:
			id = p.At.ID
		case p.Found != nil:
			id = p.Found.ID
		}
		if ok && id == name && shellWords(id, version) {
			c.name(id, version, strings.Join(c.GoBin, "")+id)
			return
		}
	}
}

// takeNodeProgram installs the one package of the grant of tool in a folder of
// this run. A grant that names no package below node_modules is of the one the
// install words name, where they name one; with more, a place stays.
func (c *ciFill) takeNodeProgram(tool string, programs []modelplugin.Program, words []string) {
	for _, p := range programs {
		id, at, manifest := "", "", ""
		switch {
		case p.At != nil:
			id, at, manifest = p.At.ID, p.At.Path, p.At.Path
		case p.Script != nil:
			id, at, manifest = p.Script.ID, "node_modules/.bin/"+p.Script.ID, p.Script.Manifest
		default:
			continue
		}
		named := namedPackages(words)
		pkg := modelplugin.PackageBelow(manifest)
		if pkg == "" && p.At != nil && len(named) == 1 {
			pkg, at = named[0][:strings.LastIndex(named[0], "@")], "node_modules/.bin/"+id
		}
		for _, w := range named {
			version, ok := strings.CutPrefix(w, pkg+"@")
			if !ok || pkg == "" || !shellWords(tool, id, version, w, at) {
				continue
			}
			folder := "$RUNNER_TEMP/gragas-tools/" + tool
			c.Outside = append(c.Outside, `npm install --prefix "`+folder+`" `+w)
			c.name(id, version, folder+"/"+at)
			return
		}
		c.Others = append(c.Others, tool)
		return
	}
}

// shellWords says whether each of parts is a word of a command, which holds nothing
// a shell or a JSON string reads as its own.
func shellWords(parts ...string) bool {
	return !slices.ContainsFunc(parts, func(s string) bool { return s == "" || strings.Trim(s, installWord) != "" })
}

// name adds an entry to the tools file, a line of its step, unless one of the
// same key is there: gragas refuses a tools file that writes a key twice.
func (c *ciFill) name(id, version, program string) {
	key := `"` + id + "@" + version + `": `
	if !slices.ContainsFunc(c.Machine, func(e string) bool { return strings.HasPrefix(e, key) }) {
		c.Machine = append(c.Machine, key+`"`+program+`"`)
	}
}
