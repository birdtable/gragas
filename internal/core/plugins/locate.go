package plugins

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// The bounds of what a locate reads out of a project's files.
const (
	// maxLocatedManifest is the most bytes a package manifest is read to.
	maxLocatedManifest = 1 << 20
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

// ErrNotLocated is what an error matches when the project's files and folders do
// not say where a build is or which version of it, or of a tool, is installed: a
// manifest missing, not a document, or holding no word or a refused one at a
// pointer; no one name that fits a tool's installed_at.
// A path that leaves the project matches port.ErrOutside as well.
var ErrNotLocated = errors.New("the installed build is not located")

// PackageName is the name of the package release is published as, at l.Name in
// its manifest at l.Manifest, held to a package's name.
func PackageName(t port.Tree, release model.Root, l plugin.LocateNpm) (string, error) {
	name, err := wordAt(t, release, l.Manifest, l.Name, "the release's manifest")
	if err != nil {
		return "", err
	}
	return heldName(name)
}

// PackageNameIn is PackageName of a manifest the caller read, held to the same
// bound.
func PackageNameIn(manifest []byte, l plugin.LocateNpm) (string, error) {
	if len(manifest) > maxLocatedManifest {
		return "", fmt.Errorf("%w: the release's manifest at %s: %w: over %d bytes", ErrNotLocated, plugin.Shown(l.Manifest), errTooLarge, int64(maxLocatedManifest))
	}
	name, err := wordIn(manifest, l.Manifest, l.Name, "the release's manifest")
	if err != nil {
		return "", err
	}
	return heldName(name)
}

// heldName is name once it is a package's name.
func heldName(name string) (string, error) {
	if !packageName.MatchString(name) {
		return "", fmt.Errorf("%w: the release's manifest names the package %s, which is not a package's name", ErrNotLocated, plugin.Shown(name))
	}
	return name, nil
}

// OpenBuild opens the folder of the package name, as PackageName answers it,
// below resolveFrom in project, by Tree.OpenIn: two names of one folder answer
// the same root. A folder that is not there matches fs.ErrNotExist too, and
// one a link leads out of project to port.ErrOutside.
func OpenBuild(t port.Tree, project model.Root, resolveFrom, name string) (model.Root, error) {
	dir, err := t.OpenIn(project, resolveFrom+"/"+name)
	if err != nil {
		return "", fmt.Errorf("%w: the folder of %s below %s: %w", ErrNotLocated, plugin.Shown(name), plugin.Shown(resolveFrom), err)
	}
	return dir, nil
}

// BuildVersion is the version of the build of the package name opened at dir,
// at l.Version in its own manifest at l.Manifest, held to a version's letters.
func BuildVersion(t port.Tree, dir model.Root, name string, l plugin.LocateNpm) (string, error) {
	version, err := wordAt(t, dir, l.Manifest, l.Version, "the manifest of "+plugin.Shown(name))
	if err != nil {
		return "", err
	}
	if !buildVersion.MatchString(version) {
		return "", fmt.Errorf("%w: the manifest of %s states the version %s, which is not a version", ErrNotLocated, plugin.Shown(name), plugin.Shown(version))
	}
	return version, nil
}

// wordAt is the string at pointer, of at most maxLocatedWord bytes, in the
// document at file of root, which holds at most maxLocatedManifest bytes;
// what names it in a refusal is what.
func wordAt(t port.Tree, root model.Root, file, pointer, what string) (string, error) {
	b, err := readBounded(t, root, file, maxLocatedManifest)
	if err != nil {
		return "", fmt.Errorf("%w: %s at %s: %w", ErrNotLocated, what, plugin.Shown(file), err)
	}
	return wordIn(b, file, pointer, what)
}

// wordIn is the string at pointer in the document b, the bytes of file.
func wordIn(b []byte, file, pointer, what string) (string, error) {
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

// errTooLarge is a located file over its bound.
var errTooLarge = errors.New("the file is over its bound")

// readBounded is the file at file under root, read by Tree.ReadWithin (which
// follows no link) when it holds at most limit bytes: no more than limit+1
// bytes are read, so a file that grows while it is read is refused, never
// read whole. It reads with port.AnyName, not SoleName: a package manager's store
// hard-links the files it installs, and SoleName refuses a file of more than
// one name.
func readBounded(t port.Tree, root model.Root, file string, limit int64) ([]byte, error) {
	b, err := t.ReadWithin(root, file, limit, port.AnyName)
	if errors.Is(err, pluginbundle.ErrOverBound) {
		return nil, fmt.Errorf("%w: over %d bytes: %w", errTooLarge, limit, err)
	}
	return b, err
}
