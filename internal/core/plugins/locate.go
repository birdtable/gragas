package plugins

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// The bounds of what a locate reads out of a project's files.
const (
	// maxLocatedManifest is the most bytes a package manifest is read to.
	maxLocatedManifest = 1 << 20
	// maxLocatedGoFile is the most bytes a modfile or a go.sum is read to.
	maxLocatedGoFile = 8 << 20
	// maxLocatedWord is the most bytes a package name or a version is.
	maxLocatedWord = 214
)

var (
	// packageName is a package's name as a registry holds one, with or
	// without its scope: never empty, never . or .., never a second /, and
	// never a backslash, so it is one folder or a scope and a folder below
	// resolve_from and nothing else.
	packageName = regexp.MustCompile(`^(@[A-Za-z0-9_~-][A-Za-z0-9._~-]*/)?[A-Za-z0-9_~-][A-Za-z0-9._~-]*$`)
	// buildVersion is a version as a package manifest states one: a
	// semantic version's letters and nothing a screen or a path reads as
	// more.
	buildVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]*$`)
)

// ErrNotLocated is what an error of LocateNpm and LocateGoTool matches when the project's
// files do not say where the build is or which version it is: a manifest
// missing, not a document, or holding no word or a refused one at a pointer;
// a modfile that requires the module at no version or replaces it; a go.sum
// with no hash of it.
// A path that leaves the project matches port.ErrOutside as well.
var ErrNotLocated = errors.New("the installed build is not located")

// Located is the project's installed build of a plugin's release: the
// package it is and its version, both as the project's files state them.
type Located struct {
	// Name is the build's package name, as the release's manifest states it.
	Name string
	// Version is the installed build's version, as its own manifest states
	// it below resolve_from, or the require line of the modfile.
	Version string
	// Hash is the go.sum hash of a Go tool's module at Version, h1: and its
	// digest; empty for a package.
	Hash string
}

// LocateNpm finds the project's installed build of a release by the
// plugin's npm locate. It reads the package name at l.Name in the manifest
// at l.Manifest of release, then opens resolveFrom/<name> in project and
// reads the version at l.Version in the manifest at l.Manifest there.
//
// The folder is opened by Tree.OpenIn, so a link on its path is followed
// only where it leads to a folder inside project, as a package manager that
// links node_modules/<name> into a store of its own lays it out; a link that
// leads out matches port.ErrOutside. Each manifest is read by Tree.Read,
// which follows no link. The name is held to a package name before it is a
// path, so no name climbs or names a second folder. It reads and runs
// nothing else.
func LocateNpm(t port.Tree, release, project model.Root, resolveFrom string, l plugin.LocateNpm) (Located, error) {
	name, err := npmName(t, release, l)
	if err != nil {
		return Located{}, err
	}
	dir, err := t.OpenIn(project, resolveFrom+"/"+name)
	if err != nil {
		return Located{}, fmt.Errorf("%w: the folder of %s below %s: %w", ErrNotLocated, plugin.Shown(name), plugin.Shown(resolveFrom), err)
	}
	version, err := wordAt(t, dir, l.Manifest, l.Version, "the manifest of "+plugin.Shown(name))
	if err != nil {
		return Located{}, err
	}
	if !buildVersion.MatchString(version) {
		return Located{}, fmt.Errorf("%w: the manifest of %s states the version %s, which is not a version", ErrNotLocated, plugin.Shown(name), plugin.Shown(version))
	}
	return Located{Name: name, Version: version}, nil
}

// BuildName is the build's package name, the value of {build} in an
// import's target, as the release states it, so it is answered before any
// build is installed: for an npm locate, the name at l.Npm.Name in the
// manifest at l.Npm.Manifest of release, held to a package's name; for a Go
// tool, its module, held to a module path go accepts. It reads the release
// alone, by Tree.Read, which follows no link, and nothing of the project.
func BuildName(t port.Tree, release model.Root, l plugin.Locate) (string, error) {
	switch {
	case l.Npm != nil && l.GoTool == nil:
		return npmName(t, release, *l.Npm)
	case l.GoTool != nil && l.Npm == nil:
		if err := module.CheckPath(l.GoTool.Module); err != nil {
			return "", fmt.Errorf("%w: the module %s is not a module path go accepts", ErrNotLocated, plugin.Shown(l.GoTool.Module))
		}
		return l.GoTool.Module, nil
	}
	return "", fmt.Errorf("%w: the plugin states no one form of locate", ErrNotLocated)
}

// npmName is the package name at l.Name in the manifest at l.Manifest of
// release, held to a package's name, so it is one folder or a scope and a
// folder below resolve_from and nothing else.
func npmName(t port.Tree, release model.Root, l plugin.LocateNpm) (string, error) {
	name, err := wordAt(t, release, l.Manifest, l.Name, "the release's manifest")
	if err != nil {
		return "", err
	}
	if !packageName.MatchString(name) {
		return "", fmt.Errorf("%w: the release's manifest names the package %s, which is not a package's name", ErrNotLocated, plugin.Shown(name))
	}
	return name, nil
}

// wordAt is the string at pointer, of at most maxLocatedWord bytes, in the
// document at file of root, which holds at most maxLocatedManifest bytes;
// what names it in a refusal is what.
func wordAt(t port.Tree, root model.Root, file, pointer, what string) (string, error) {
	b, err := readBounded(t, root, file, maxLocatedManifest)
	if err != nil {
		return "", fmt.Errorf("%w: %s at %s: %w", ErrNotLocated, what, plugin.Shown(file), err)
	}
	doc, err := ordered.ParseStrict(b)
	if err != nil {
		return "", fmt.Errorf("%w: %s at %s is not a document: %w", ErrNotLocated, what, plugin.Shown(file), err)
	}
	v, ok := ordered.Pointer(doc, pointer)
	s, isString := v.(string)
	if !ok || !isString || s == "" {
		return "", fmt.Errorf("%w: %s at %s holds no word at %s", ErrNotLocated, what, plugin.Shown(file), plugin.Shown(pointer))
	}
	if len(s) > maxLocatedWord {
		return "", fmt.Errorf("%w: %s at %s holds over %d bytes at %s", ErrNotLocated, what, plugin.Shown(file), maxLocatedWord, plugin.Shown(pointer))
	}
	return s, nil
}

// LocateGoTool finds the project's Go tool by the plugin's go-tool locate:
// the version of l.Module from its require line in the modfile at l.Modfile
// of project, and its hash from the go.sum beside it. The modfile is parsed
// by modfile.Parse, as go reads a main module's, so its replace lines are
// read: a replace of the module is refused by name, since the build would
// then be other than the version required. Each file is read by Tree.Read,
// which follows no link. It reads and runs nothing else.
func LocateGoTool(t port.Tree, project model.Root, l plugin.LocateGoTool) (Located, error) {
	b, err := readBounded(t, project, l.Modfile, maxLocatedGoFile)
	if err != nil {
		return Located{}, fmt.Errorf("%w: the modfile at %s: %w", ErrNotLocated, plugin.Shown(l.Modfile), err)
	}
	f, err := modfile.Parse(l.Modfile, b, nil)
	if err != nil {
		return Located{}, fmt.Errorf("%w: the modfile at %s is not one go reads: %s", ErrNotLocated, plugin.Shown(l.Modfile), plugin.Shown(err.Error()))
	}
	for _, r := range f.Replace {
		if r.Old.Path == l.Module {
			return Located{}, fmt.Errorf("%w: the modfile at %s replaces %s, so its build is not the version it requires", ErrNotLocated, plugin.Shown(l.Modfile), plugin.Shown(l.Module))
		}
	}
	version := ""
	for _, r := range f.Require {
		if r.Mod.Path == l.Module {
			version = r.Mod.Version
		}
	}
	if version == "" {
		return Located{}, fmt.Errorf("%w: the modfile at %s requires no version of %s", ErrNotLocated, plugin.Shown(l.Modfile), plugin.Shown(l.Module))
	}
	if err := module.Check(l.Module, version); err != nil {
		return Located{}, fmt.Errorf("%w: the modfile at %s requires %s at %s, which go refuses", ErrNotLocated, plugin.Shown(l.Modfile), plugin.Shown(l.Module), plugin.Shown(version))
	}
	sum := path.Join(path.Dir(l.Modfile), "go.sum")
	s, err := readBounded(t, project, sum, maxLocatedGoFile)
	if err != nil {
		return Located{}, fmt.Errorf("%w: the go.sum at %s: %w", ErrNotLocated, plugin.Shown(sum), err)
	}
	for line := range strings.Lines(string(s)) {
		w := strings.Fields(line)
		if len(w) == 3 && w[0] == l.Module && w[1] == version && strings.HasPrefix(w[2], "h1:") && len(w[2]) > len("h1:") {
			return Located{Name: l.Module, Version: version, Hash: w[2]}, nil
		}
	}
	return Located{}, fmt.Errorf("%w: the go.sum at %s holds no hash of %s at %s", ErrNotLocated, plugin.Shown(sum), plugin.Shown(l.Module), plugin.Shown(version))
}

// errTooLarge is a located file over its bound.
var errTooLarge = errors.New("the file is over its bound")

// readBounded is the file at file under root, read by Tree.Read (which
// follows no link), when it holds at most limit bytes. Tree.Read answers a
// file whole, so its size is asked first and a file over the bound is never
// read; one that grew between the two is refused after. ReadSoleWithin is not
// used: a package manager's store hard-links the files it installs, and that
// read refuses a file of more than one name.
func readBounded(t port.Tree, root model.Root, file string, limit int64) ([]byte, error) {
	e, err := t.Stat(root, file)
	if err != nil {
		return nil, err
	}
	if e.Size > limit {
		return nil, fmt.Errorf("%w: %d bytes, over %d", errTooLarge, e.Size, limit)
	}
	b, err := t.Read(root, file)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%w: over %d bytes", errTooLarge, limit)
	}
	return b, nil
}
