package project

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

// Scope is what applies to a path of a project: the pin's parts and kinds,
// narrowed by the nearest manifest.
type Scope struct {
	// Manifest is the file that narrows the folder, a manifest or a package's
	// pin with tags, relative to the repository's root, "" when none does.
	Manifest string
	// Pinned says that Manifest is a package's pin.
	Pinned bool
	// Parts are the parts in play, in the manifest's order, or the pin's.
	Parts []string
	// Kinds are the kinds declared: the manifest's, or the pin's when it
	// names none.
	Kinds []string
	// implied are those of Kinds that a tag implies and nothing declares, and
	// under are, for each declared kind that implies others, those, as
	// Implying sets them.
	implied []string
	under   map[string][]string
	// Tags are the pin's tags of every other dimension, each dimension:name; a
	// manifest does not narrow them.
	Tags []string
	// Day is the day the scope is answered on, YYYY-MM-DD, for a line of the
	// project that ends: whoever asks hands it in, and nothing reads a clock.
	Day string
	// Skips are the pin's lines of skip, their paths from the repository's
	// root, as Under sets them.
	Skips []model.Skip
	// Take are the lines of take, their paths as those of Skips; nil takes every
	// rule that fits.
	Take []model.Take
	// Name is the manifest's label, "" when it has none.
	Name string
	// Widened are the findings of a manifest that names a part or a kind the
	// pin does not: what it names so is left out of Parts and Kinds.
	Widened []Finding
}

// ScopeOf answers what applies to rel, a path of a file or a folder,
// slash-separated and relative to the repository's root, "" for the root.
// The manifest is the nearest one at rel or above it, up to the folder that
// holds the pin; one package's manifest is not added to another's. The tree
// is not listed. A rel that is not a clean path of the root matches
// port.ErrOutside and nothing is read, and so does one outside the pin's
// folder.
func ScopeOf(tree port.Tree, l Loaded, names Names, rel string) (Scope, error) {
	dir, err := folderOf(tree, l, rel)
	if err != nil {
		return Scope{}, err
	}
	out := ScopeFrom(l.Pin.Tags)
	for ; ; dir = up(dir) {
		file := path.Join(dir, names.Manifest)
		tagged := l.taggedAt(dir)
		e, err := tree.Stat(l.Root, file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if tagged != nil {
				return out.Packaged(tagged.Path, tagged.Pin), nil
			}
		case err != nil:
			return Scope{}, &FileError{finding(file, 0, "cannot be read: %v", err)}
		case tagged != nil:
			return Scope{}, &FileError{finding(tagged.Path, 0, "has tags and %s is there: a folder has one of the two: take the manifest out", file)}
		case e.Dir:
			return Scope{}, &FileError{Finding{Path: file, Msg: "is a folder: a manifest is a file"}}
		default:
			return narrowed(tree, l, file, out)
		}
		if dir == l.Folder || dir == "" {
			return out, nil
		}
	}
}

// taggedAt is the package of the folder dir whose pin has tags, or nil.
func (l Loaded) taggedAt(dir string) *PackagePin {
	for i, p := range l.Packages {
		if len(p.Pin.Tags) > 0 && path.Join(l.Folder, p.Folder) == dir {
			return &l.Packages[i]
		}
	}
	return nil
}

// Packaged is s, the pin's scope, with the parts of the tags of the package's
// pin at file, and their kinds where they name any: what a manifest of the
// same would say.
func (s Scope) Packaged(file string, pin model.Pin) Scope {
	out := Scope{Manifest: file, Pinned: true, Parts: pin.Parts(), Kinds: s.Kinds, Tags: s.Tags}
	if kinds := pin.Kinds(); len(kinds) > 0 {
		out.Kinds = kinds
	}
	return out
}

// folderOf is the folder rel is, or is in, once rel is held to the pin's
// folder.
func folderOf(tree port.Tree, l Loaded, rel string) (string, error) {
	if rel == "" {
		rel = "."
	}
	if !fs.ValidPath(rel) {
		return "", fmt.Errorf("%q is not a path of the project: %w", rel, port.ErrOutside)
	}
	if rel == "." {
		rel = ""
	}
	if l.Folder != "" && rel != l.Folder && !strings.HasPrefix(rel, l.Folder+"/") {
		return "", fmt.Errorf("%q is not below %s, the folder of the project's pin: %w", rel, l.Folder, port.ErrOutside)
	}
	if rel == "" {
		return "", nil
	}
	e, err := tree.Stat(l.Root, rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A path not written yet takes the scope of the place it would be in.
		return rel, nil
	case err != nil:
		return "", fmt.Errorf("look at %s: %w", rel, err)
	case e.Dir:
		return rel, nil
	}
	return up(rel), nil
}

// narrowed is pin, the pin's scope, narrowed by the manifest at file.
func narrowed(tree port.Tree, l Loaded, file string, pin Scope) (Scope, error) {
	data, err := tree.Read(l.Root, file)
	if err != nil {
		return Scope{}, &FileError{finding(file, 0, "cannot be read: %v", err)}
	}
	return NarrowedBy(l.PinPath, pin, file, data)
}

// NarrowedBy is pin, the scope of the pin at pinPath, narrowed by data, the
// manifest at file.
func NarrowedBy(pinPath string, pin Scope, file string, data []byte) (Scope, error) {
	m, err := ParseManifest(file, data)
	if err != nil {
		return Scope{}, err
	}
	out := Scope{Manifest: file, Name: m.Name, Kinds: pin.Kinds, Tags: pin.Tags}
	within := func(what string, named, allowed []string) []string {
		var kept []string
		for _, n := range named {
			if slices.Contains(allowed, n) {
				kept = append(kept, n)
				continue
			}
			out.Widened = append(out.Widened, finding(file, 0,
				"names the %s %s, which %s does not: a manifest narrows the pin and never widens it: take it out, or add it to the pin",
				what, n, pinPath))
		}
		return kept
	}
	out.Parts = within("part", m.Parts, pin.Parts)
	if len(m.Kinds) > 0 {
		out.Kinds = within("kind", m.Kinds, pin.Kinds)
	}
	return out, nil
}

// ToolFiles are a tool and the names its config may have, as its adapter
// gives them, the first that is there winning.
type ToolFiles struct {
	Tool  string
	Files []string
}

// ConfigFile is a tool's config file that applies to a path.
type ConfigFile struct {
	Tool string
	// Path is relative to the repository's root.
	Path string
}

// ConfigSet answers the config set of rel, a path as ScopeOf takes one: for
// each tool, in the order given, the nearest file of one of its names at rel
// or above it, up to the repository's root. A tool with none has no row.
func ConfigSet(tree port.Tree, l Loaded, tools []ToolFiles, rel string) ([]ConfigFile, error) {
	start, err := folderOf(tree, l, rel)
	if err != nil {
		return nil, err
	}
	var out []ConfigFile
	for _, t := range tools {
		file, err := nearest(tree, l, start, t.Files)
		if err != nil {
			return nil, err
		}
		if file != "" {
			out = append(out, ConfigFile{Tool: t.Tool, Path: file})
		}
	}
	return out, nil
}

// nearest is the first of names that is a file in dir or a folder above it,
// nearest folder first, "" when none is.
func nearest(tree port.Tree, l Loaded, dir string, names []string) (string, error) {
	for ; ; dir = up(dir) {
		for _, n := range names {
			file := path.Join(dir, n)
			e, err := tree.Stat(l.Root, file)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return "", fmt.Errorf("look for %s: %w", file, err)
			case !e.Dir:
				return file, nil
			}
		}
		if dir == "" {
			return "", nil
		}
	}
}
