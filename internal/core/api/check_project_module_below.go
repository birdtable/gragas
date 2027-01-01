package coreapi

// A tool that needs a Go module reads the packages of the module it starts in.
// A module of a folder below the project's is none of them: a command has to
// start in it, or name it whole where a go.work uses it. Where none is found to,
// its files are judged by the tool's rules and read by nothing.

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const goModFile = "go.mod"

// modulesUnrun are the rows of the Go modules below the project's folder that
// hold a file of a unit src has a rule in, and that no command is found to run
// src's tool over.
func (p pluginTools) modulesUnrun(tree port.Tree, l project.Loaded, src audit.Source, units []unit, inUnit [][]audit.Binding, tracked audit.TrackedFiles) []model.NotChecked {
	m := p.manifests[src.Tool]
	program := runProgram(m)
	if !needsGoModule(m) || program == "" || len(p.commands) == 0 {
		return nil
	}
	held := p.modulesHeld(l.Folder, src, units, inUnit, tracked.Paths)
	if len(held) == 0 {
		return nil
	}
	repo, err := tree.FS(l.Root)
	if err != nil {
		return []model.NotChecked{{Msg: "which Go modules a command runs " + src.Tool + " in was not checked: " + p.show(err.Error())}}
	}
	ran, unsure, unknown := ranOver(repo, l.Folder, program, p.commands, units, wordsOfRun(m))
	var rows []model.NotChecked
	for _, dir := range held {
		if slices.ContainsFunc(ran, func(r reached) bool { return r.covers(repo, dir) }) {
			continue
		}
		says := "no command was found that runs " + src.Tool + " in " + p.show(dir)
		if unknown || slices.Contains(unsure, dir) {
			says = "it is not known whether a command runs " + src.Tool + " in " + p.show(dir)
		}
		rows = append(rows, model.NotChecked{Msg: says})
	}
	return rows
}

// modulesHeld are the folders of the modules below folder that hold a Go file of
// a unit with a rule of src. A folder that ./... passes over holds none, and
// nor does another project's.
func (p pluginTools) modulesHeld(folder string, src audit.Source, units []unit, inUnit [][]audit.Binding, tracked []string) []string {
	top := path.Join(".", folder)
	modules := map[string]bool{}
	for _, f := range tracked {
		if path.Base(f) == goModFile {
			modules[path.Dir(f)] = true
		}
	}
	var out []string
	for _, f := range tracked {
		if !strings.HasSuffix(f, ".go") {
			continue
		}
		module := path.Dir(f)
		for module != "." && !modules[module] {
			module = path.Dir(module)
		}
		if module == top || !modules[module] || !liesIn(module, top) || slices.Contains(out, module) ||
			passedOver(strings.TrimPrefix(f, top+"/")) || slices.ContainsFunc(p.nested, func(dir string) bool { return liesIn(f, dir) }) {
			continue
		}
		if i := unitHolding(units, f); i >= 0 && i < len(inUnit) && len(takenBy(inUnit[i], src)) > 0 {
			out = append(out, module)
		}
	}
	slices.Sort(out)
	return out
}

// liesIn says whether p is dir or lies below it.
func liesIn(p, dir string) bool { return dir == "." || p == dir || strings.HasPrefix(p, dir+"/") }

// passedOver says whether ./... takes no file at p.
func passedOver(p string) bool {
	return slices.ContainsFunc(strings.Split(p, "/"), func(name string) bool {
		return name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
	})
}

// unitHolding is the unit of the deepest folder that holds file, -1 where none does.
func unitHolding(units []unit, file string) int {
	found, deepest := -1, -1
	for i, u := range units {
		if dir := path.Join(".", u.dir); liesIn(file, dir) && len(dir) > deepest {
			found, deepest = i, len(dir)
		}
	}
	return found
}

// reached is what one command runs a tool over: the folder it starts in, and
// the folder it names with /..., "" where it names no package.
type reached struct{ start, named string }

// covers says whether r runs over the whole module at dir.
func (r reached) covers(repo fs.FS, dir string) bool {
	if r.named == "" {
		return r.start == dir
	}
	return r.named == dir && (r.start == dir || workUses(repo, r.start, dir))
}

// ranOver is what the commands of the files of places run program over, the
// folders one may run it over whole, and whether there is one that could not be
// followed.
func ranOver(repo fs.FS, folder, program string, places []string, units []unit, lines [][]string) (out []reached, unsure []string, unknown bool) {
	files, whole := commandFiles(repo, folder, places, units)
	unknown = !whole
	for _, file := range files {
		text, unread := readCommands(repo, file)
		// an action named after the program starts where its inputs say
		unknown = unknown || unread || strings.Contains(text, "/"+program+"-action")
		for _, step := range stepsOf(file, text, program, lines...) {
			unknown = unknown || step.moved
			unsure = append(unsure, step.unsure...)
			for _, start := range step.plain {
				out = append(out, reached{start: start})
			}
			for _, p := range step.packages {
				if varies(p.path) {
					unknown = true
					continue
				}
				if tree, all := strings.CutSuffix(p.path, "..."); all {
					out = append(out, reached{start: p.dir, named: path.Join(p.dir, tree)})
				}
			}
		}
	}
	return out, unsure, unknown
}

// workUses says whether the go.work the go command takes when started in start,
// the nearest at or above it, uses the module at dir.
func workUses(repo fs.FS, start, dir string) bool {
	for at := start; ; at = path.Dir(at) {
		text, err := readCapped(repo, path.Join(at, "go.work"))
		if err == nil {
			return slices.ContainsFunc(usedModules(text), func(used string) bool { return path.Join(at, used) == dir })
		}
		if at == "." || at == ".." || at == "/" {
			return false
		}
	}
}

// usedModules are the folders the use lines of a go.work name.
func usedModules(text string) []string {
	var out []string
	block := false
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "//")
		words := strings.Fields(line)
		switch {
		case len(words) == 0:
			continue
		case block && words[0] == ")":
			block = false
			continue
		case words[0] == "use(" || words[0] == "use" && len(words) > 1 && words[1] == "(":
			block = true
			continue
		case words[0] == "use" && len(words) > 1:
			words = words[1:]
		case !block:
			continue
		}
		out = append(out, strings.Trim(words[0], "\"`"))
	}
	return out
}
