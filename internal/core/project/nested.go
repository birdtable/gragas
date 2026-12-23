package project

// A folder below the pin's folder with a pin of its own is a project of its
// own: the outer check reads no manifest or config set below it. A pin that is
// a link or cannot be read is no project, so that neither hides a folder.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// Nested are the folders below the pin's that have a pin of their own.
type Nested struct {
	// Projects are the folders that are projects of their own, in path order.
	Projects []string
	// Refused are the folders whose pin makes no project, in path order, each
	// with why. They are read as if they had no pin.
	Refused []Finding
}

// Holds says whether p is a project's folder, or a path below one.
func (n Nested) Holds(p string) bool {
	return slices.ContainsFunc(n.Projects, func(dir string) bool {
		return p == dir || strings.HasPrefix(p, dir+"/")
	})
}

// NestedOf finds the nested projects among paths, the files of the
// repository: each folder below l.Folder where paths hold a pin, as JSON or in
// the YAML form, or a .gragas that is no folder. A folder named as the pin's
// own, .gragas, is never one. A project is one whose pin is
// read with no link followed, and parses.
func NestedOf(tree port.Tree, names port.FileNames, l Loaded, paths []string) Nested {
	pinFile := l.PinPath
	if l.Folder != "" {
		pinFile = strings.TrimPrefix(pinFile, l.Folder+"/")
	}
	yamlFile := strings.TrimSuffix(pinFile, path.Ext(pinFile)) + ".yaml"
	var dirs []string
	for _, p := range paths {
		for _, name := range []string{pinFile, yamlFile, path.Dir(pinFile)} {
			dir, ok := strings.CutSuffix(p, "/"+name)
			if ok && dir != l.Folder && path.Base(dir) != path.Base(path.Dir(pinFile)) && (l.Folder == "" || strings.HasPrefix(dir, l.Folder+"/")) {
				dirs = append(dirs, dir)
			}
		}
	}
	slices.Sort(dirs)
	var out Nested
	for _, dir := range slices.Compact(dirs) {
		pin, old := path.Join(dir, pinFile), path.Join(dir, yamlFile)
		data, err := tree.ReadWithin(l.Root, pin, maxPinLine+1, port.AnyName)
		if err == nil {
			_, err = ParsePin(names, pin, data)
		}
		switch {
		case err == nil:
			out.Projects = append(out.Projects, dir)
		case errors.Is(err, fs.ErrNotExist):
			if _, err := tree.Stat(l.Root, old); err == nil {
				out.Refused = append(out.Refused, finding(dir, 0, "%s is a YAML pin, which gragas does not read", old))
			}
		default:
			out.Refused = append(out.Refused, finding(dir, 0, "%s", pinRefusal{pin, err}))
		}
	}
	return out
}

// NestedAbove is NestedOf over dir and the folders above it, so what it finds
// holds dir, or is dir: the nested project of a path, and the folders above it
// whose pin makes none. dir is slash-separated and relative to the repository's
// root.
func NestedAbove(tree port.Tree, names port.FileNames, l Loaded, dir string) Nested {
	own := path.Base(path.Dir(l.PinPath))
	var paths []string
	for ; dir != "." && dir != ""; dir = path.Dir(dir) {
		// a folder that is not there has no pin to speak of
		if _, err := tree.Stat(l.Root, path.Join(dir, own)); !errors.Is(err, fs.ErrNotExist) {
			paths = append(paths, path.Join(dir, own))
		}
	}
	return NestedOf(tree, names, l, paths)
}

// InNested is a path of a nested project asked for from the outer one, which
// neither answers for it nor records it.
type InNested struct {
	// Path is the path, and Folder the nested project's, both from the
	// repository's root.
	Path, Folder string
	// Line are the words of the command to type in Folder.
	Line []string
	// Also are the other nested projects a path was asked of, which Line does
	// not answer.
	Also []string
}

func (e *InNested) Error() string {
	said := fmt.Sprintf("%s is in %s, a project of its own: run the next line from %s", e.Path, e.Folder, e.Folder)
	var also strings.Builder
	for _, folder := range e.Also {
		also.WriteString("; " + folder + " is a project of its own too")
	}
	return said + also.String()
}

// pinRefusal is why the pin at file, refused with err, makes no project.
type pinRefusal struct {
	file string
	err  error
}

func (r pinRefusal) String() string {
	if e, ok := errors.AsType[*PinError](r.err); ok {
		return e.Error()
	}
	return fmt.Sprintf("%s cannot be read, and a link is not followed: %v", r.file, r.err)
}

// masked says the refusal with mask over the words a PinError quotes, each
// before it is escaped, and over the pin's own path.
func (r pinRefusal) masked(mask func(string) string) any {
	if e, ok := errors.AsType[*PinError](r.err); ok {
		f := e.Finding
		f.Mask(mask)
		f.Path = mask(f.Path)
		return f.String()
	}
	return fmt.Sprintf("%s cannot be read, and a link is not followed: %s", mask(r.file), mask(r.err.Error()))
}
