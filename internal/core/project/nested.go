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

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Nested are the folders below the pin's that have a pin of their own.
type Nested struct {
	// Projects are the folders that are projects of their own, in path order.
	Projects []string
	// OldForm are those of Projects whose pin has the old form, to be set up
	// anew in that folder.
	OldForm []string
	// Refused are the folders whose pin makes no project, in path order, each
	// with why. They are read as if they had no pin.
	Refused []Finding
	// New are the folders whose pin makes a project now and made none at the
	// merge base, in path order. They are read as if they had no pin.
	New []string
	// Packages are the folders whose pin has the form of a package's, in path
	// order, and Pins those of them that are the outer project's, once
	// Packaged read them.
	Packages []string
	Pins     []PackagePin
	// Was are the folders of Packages that were projects of their own at the
	// merge base; Gained those of New, and Broke those of Refused, that held a
	// package's pin there.
	Was, Gained, Broke []string
	// Unasked is why the merge base could not be asked for the pins of
	// Projects and Packages, "" where it was, or where there are none.
	Unasked string
}

// Holds says whether p is a project's folder, or a path below one.
func (n Nested) Holds(p string) bool {
	return slices.ContainsFunc(n.Projects, func(dir string) bool {
		return p == dir || strings.HasPrefix(p, dir+"/")
	})
}

// NestedOf finds the nested projects among paths, the files of the
// repository: each folder below l.Folder where paths hold a pin, or a .gragas
// that is no folder. A folder named as the pin's
// own, .gragas, is never one. A project is one whose pin is
// read with no link followed, and parses or has the old form.
func NestedOf(tree port.Tree, names port.FileNames, l Loaded, paths []string) Nested {
	pinFile := l.pinName()
	var out Nested
	for _, dir := range nestedDirs(l, paths) {
		pin := path.Join(dir, pinFile)
		data, err := tree.ReadWithin(l.Root, pin, maxPinLine+1, port.AnyName)
		if err == nil {
			_, err = ParsePin(names, pin, data)
		}
		switch {
		case err == nil:
			out.Projects = append(out.Projects, dir)
		case oldForm(pin, data, err):
			out.Projects, out.OldForm = append(out.Projects, dir), append(out.OldForm, dir)
		case errors.Is(err, fs.ErrNotExist):
		case isPackagePin(pin, data):
			out.Packages = append(out.Packages, dir)
		default:
			out.Refused = append(out.Refused, finding(dir, 0, "%s", pinRefusal{pin, err}))
		}
	}
	return out
}

// nestedDirs are the folders below l.Folder where paths hold a pin, or a
// .gragas that is no folder, in path order.
func nestedDirs(l Loaded, paths []string) []string {
	pinFile := l.pinName()
	var dirs []string
	for _, p := range paths {
		for _, name := range []string{pinFile, path.Dir(pinFile)} {
			dir, ok := strings.CutSuffix(p, "/"+name)
			if ok && dir != l.Folder && path.Base(dir) != path.Base(path.Dir(pinFile)) && (l.Folder == "" || strings.HasPrefix(dir, l.Folder+"/")) {
				dirs = append(dirs, dir)
			}
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// pinName is the path of a pin from the folder of its project.
func (l Loaded) pinName() string {
	if l.Folder == "" {
		return l.PinPath
	}
	return strings.TrimPrefix(l.PinPath, l.Folder+"/")
}

// Since is n held to the pins of the merge base, which at reads by their paths:
// a project is one whose pin made it one there. at answers an error matching
// fs.ErrNotExist where the base has no such file, and port.ErrLinked where it
// has a link; any other ends the read. A project that lies in one that stays is
// left to that one.
func (n Nested) Since(names port.FileNames, l Loaded, at func(pin string) ([]byte, error)) (Nested, error) {
	var stay, added []string
	for _, dir := range n.Projects {
		pin := path.Join(dir, l.pinName())
		data, err := at(pin)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrLinked):
			added = append(added, dir)
			continue
		case err != nil:
			return n, fmt.Errorf("%s could not be read at the merge base: %w", pin, err)
		}
		if _, err := ParsePin(names, pin, data); err != nil && !oldForm(pin, data, err) {
			added = append(added, dir)
			continue
		}
		stay = append(stay, dir)
	}
	held := Nested{Projects: stay}
	out := n
	out.Projects, out.OldForm, out.New = nil, nil, nil
	for _, dir := range n.Projects {
		if slices.Contains(added, dir) && !held.Holds(dir) {
			out.New = append(out.New, dir)
			continue
		}
		out.Projects = append(out.Projects, dir)
		if slices.Contains(n.OldForm, dir) {
			out.OldForm = append(out.OldForm, dir)
		}
	}
	return out.sincePackages(names, l, at)
}

// sincePackages is n with what the merge base's pins say of its packages, and
// of the folders that hold none any more.
func (n Nested) sincePackages(names port.FileNames, l Loaded, at func(pin string) ([]byte, error)) (Nested, error) {
	refused := make([]string, 0, len(n.Refused))
	for _, r := range n.Refused {
		refused = append(refused, r.Path)
	}
	for _, c := range []struct {
		dirs []string
		to   *[]string
		held func(pin string, data []byte) bool
	}{
		{n.Packages, &n.Was, func(pin string, data []byte) bool {
			_, err := ParsePin(names, pin, data)
			return err == nil || oldForm(pin, data, err)
		}},
		{n.New, &n.Gained, isPackagePin},
		{refused, &n.Broke, isPackagePin},
	} {
		*c.to = nil
		for _, dir := range c.dirs {
			pin := path.Join(dir, l.pinName())
			data, err := at(pin)
			switch {
			case errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrLinked):
			case err != nil:
				return n, fmt.Errorf("%s could not be read at the merge base: %w", pin, err)
			case !n.Holds(dir) && c.held(pin, data):
				*c.to = append(*c.to, dir)
			}
		}
	}
	return n, nil
}

// Packaged is n with the pins of l's own packages read into Pins: the packages
// that lie in no project of their own, so Since comes first. A package's pin
// that is wrong is an error.
func (n Nested) Packaged(tree port.Tree, names port.FileNames, l Loaded) (Nested, error) {
	n.Pins = nil
	for _, dir := range n.Packages {
		if n.Holds(dir) {
			continue
		}
		file, folder := path.Join(dir, l.pinName()), strings.TrimPrefix(dir, l.Folder+"/")
		if !skipIn(folder) {
			return n, &PinError{finding(file, 0, "lies in a folder whose name a package cannot have: no pattern, no space at either end and no control character")}
		}
		data, err := tree.ReadWithin(l.Root, file, maxPinLine+1, port.AnyName)
		if err != nil {
			return n, &PinError{finding(file, 0, "cannot be read: %v", err)}
		}
		pin, err := ParsePackagePin(names, file, l.PinPath, data)
		if err != nil {
			return n, err
		}
		for _, t := range pin.Tags {
			if !l.Untagged && !slices.Contains(l.Pin.Tags, t) {
				return n, &PinError{finding(file, 0, "has the tag %s, which %s does not: a package's tags are never wider than the project's: take it out, or add it there", t, l.PinPath)}
			}
		}
		if len(pin.Take) > 0 && !slices.ContainsFunc(l.Pin.Entries(), func(e model.PinEntry) bool { return len(e.Take) > 0 }) {
			return n, &PinError{finding(file, pin.Take[0].Line, "take adds to the take of %s, which has none: every rule is taken already, so take this one out, or write the project's take in %s", l.PinPath, l.PinPath)}
		}
		if err := (pinReader{file: file, names: names}).levelBooks(pin.Levels, l.Pin); err != nil {
			return n, err
		}
		n.Pins = append(n.Pins, PackagePin{Folder: folder, Path: file, Pin: pin})
	}
	return n, nil
}

// PackagePinsAt are the pins of l's own packages at a commit that holds the
// files paths and the nested projects of n: at reads one of them, as Since asks
// it. A package's pin that is wrong is an error.
func PackagePinsAt(names port.FileNames, l Loaded, n Nested, paths []string, at func(pin string) ([]byte, error)) ([]PackagePin, error) {
	var out []PackagePin
	for _, dir := range nestedDirs(l, paths) {
		if n.Holds(dir) {
			continue
		}
		file := path.Join(dir, l.pinName())
		data, err := at(file)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrLinked):
			continue
		case err != nil:
			return nil, fmt.Errorf("%s could not be read: %w", file, err)
		case !isPackagePin(file, data):
			continue
		}
		pin, err := ParsePackagePin(names, file, l.PinPath, data)
		if err != nil {
			return nil, err
		}
		out = append(out, PackagePin{Folder: strings.TrimPrefix(dir, l.Folder+"/"), Path: file, Pin: pin})
	}
	return out, nil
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

// WithPackagesAbove is l with the packages of dir and of the folders above it,
// which is what ScopeOf needs to answer for dir.
func WithPackagesAbove(tree port.Tree, names port.FileNames, l Loaded, dir string) (Loaded, error) {
	nested, err := NestedAbove(tree, names, l, dir).Packaged(tree, names, l)
	l.Packages = nested.Pins
	return l, err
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
