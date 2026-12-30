package release

// A release as a package (docs/spec.md S11): the three files gragas writes at
// a release's root and the judge of the finished tree. package.json and
// .gitattributes let an installer take the tag as it stands, and go.mod keeps
// the installed folders out of a Go project's own packages. A release an
// installer would change on its way is refused, since its installed copy has
// another fingerprint.

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	// PackageFile is the package.json at a release's root.
	PackageFile = "package.json"
	// AttributesFile is the one .gitattributes of a release, at its root.
	AttributesFile = ".gitattributes"
	// Attributes is all AttributesFile holds: git changes no line end of any
	// file, so a checkout has the bytes that were tagged.
	Attributes = "* -text\n"
	// GoModFile is the go.mod at a release's root: a folder that holds one is
	// a module of its own, so "go list ./..." in a project that installed the
	// release under node_modules does not go into it.
	GoModFile = "go.mod"
	// GoMod is all GoModFile holds, the same for every rulebook: a rulebook's
	// name may be @scope/name, and no module path holds an "@".
	GoMod = "module gragas.invalid/release\n"
	// maxPackageName and maxPackageVersion are the bytes a package's name and
	// its version may have.
	maxPackageName, maxPackageVersion = 214, 256
	// wholeNumber is a number with no leading zero, and prePart one part of a
	// version's -pre: such a number, or a text that is no number.
	wholeNumber = `(0|[1-9][0-9]*)`
	prePart     = `(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`
)

var (
	packageNameRE  = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	exactVersionRE = regexp.MustCompile(`^` + wholeNumber + `(\.` + wholeNumber + `){2}(-` + prePart + `(\.` + prePart + `)*)?$`)
)

// PackageName says whether name is a package's name and nothing else an
// installer could read: small ASCII letters, digits, "-", "." and "_", behind
// at most one @scope/, each step beginning with a letter or a digit. The
// folder packages are installed in is no name, in either step.
func PackageName(name string) bool {
	return len(name) <= maxPackageName && packageNameRE.MatchString(name) &&
		!slices.Contains(strings.Split(strings.TrimPrefix(name, "@"), "/"), "node_modules")
}

// ExactVersion says whether version is one exact version, major.minor.patch
// with an optional -pre part, and no number with a leading zero: no range, tag,
// address or path.
func ExactVersion(version string) bool {
	return len(version) <= maxPackageVersion && exactVersionRE.MatchString(version)
}

// Package is what a release's package.json states of it.
type Package struct {
	// Name and Version are the rulebook's name and the release's version.
	Name, Version string
	// License is the licence of the rules.
	License string
}

// keys is package.json whole: a key that is not here is refused, for an
// installer acts on others, scripts and dependencies among them.
func (p Package) keys() canon.Object {
	return canon.Object{
		"name": canon.String(p.Name), "version": canon.String(p.Version),
		"license": canon.String(p.License), "type": canon.String("module"),
	}
}

// Files are the files gragas writes at a release's root: its .gitattributes,
// its go.mod and its package.json.
func (p Package) Files() ([]model.File, error) {
	if err := p.stateable(); err != nil {
		return nil, err
	}
	data, err := canon.Encode(p.keys(), canon.Document)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", PackageFile, err)
	}
	return []model.File{{Path: AttributesFile, Data: []byte(Attributes)}, {Path: GoModFile, Data: []byte(GoMod)}, {Path: PackageFile, Data: data}}, nil
}

// stateable refuses a name or a version no package has, and no licence.
func (p Package) stateable() error {
	if !PackageName(p.Name) {
		return refuse(NotInstallable, "the rulebook's name %s is no package name", word(p.Name))
	}
	if !ExactVersion(p.Version) {
		return refuse(NotInstallable, "the release's version %s is not one exact version", word(p.Version))
	}
	if p.License == "" {
		return refuse(NotInstallable, "the rulebook states no licence for its rules, and %s states it", PackageFile)
	}
	return nil
}

// Holds judges the finished tree of the release p: paths are all its files, and
// read answers one of them. It refuses a name an installer leaves out, a
// .gitattributes or a go.mod that is not the one gragas writes, and a
// package.json that is not p's.
func (p Package) Holds(paths []string, read func(at string) ([]byte, error)) error {
	if err := p.stateable(); err != nil {
		return err
	}
	for _, at := range paths {
		if err := placed(at); err != nil {
			return err
		}
	}
	for _, at := range []string{AttributesFile, GoModFile, PackageFile} {
		if !slices.Contains(paths, at) {
			return refuse(NotInstallable, "the release holds no %s at its root, which gragas release writes", at)
		}
	}
	for _, f := range [][2]string{{AttributesFile, Attributes}, {GoModFile, GoMod}} {
		data, err := read(f[0])
		if err != nil {
			return err
		}
		if string(data) != f[1] {
			return refuse(NotInstallable, "the release's %s is not the one gragas release writes", f[0])
		}
	}
	data, err := read(PackageFile)
	if err != nil {
		return err
	}
	return p.states(data)
}

// placed refuses the path of a file that an installer leaves out, or that
// stands for one of the files gragas writes at the root.
func placed(at string) error {
	if name := leftOut(at); name != "" {
		return refuse(NotInstallable, "the release holds %s, and an installer leaves out every %s, so an installed copy would not be the release", cut(at), name)
	}
	if strings.EqualFold(path.Base(at), AttributesFile) && at != AttributesFile {
		return refuse(NotInstallable, "the release holds %s, and a release has the one %s at its root", cut(at), AttributesFile)
	}
	for _, own := range []string{PackageFile, GoModFile} {
		if strings.EqualFold(at, own) && at != own {
			return refuse(NotInstallable, "the release holds %s beside the %s gragas release writes", cut(at), own)
		}
	}
	return nil
}

// states refuses the package.json data unless it holds p's keys, each with p's
// value, and no other.
func (p Package) states(data []byte) error {
	v, err := canon.Decode(data)
	if bad, ok := errors.AsType[*canon.Error](err); ok {
		return refuse(NotInstallable, "the release's %s cannot be read as one object: %s", PackageFile, bad.Kind.String())
	}
	got, ok := v.(canon.Object)
	if !ok {
		return refuse(NotInstallable, "the release's %s is not one object", PackageFile)
	}
	want := p.keys()
	for _, key := range canon.SortedKeys(got) {
		if _, ok := want[key]; !ok {
			return refuse(NotInstallable, "the release's %s has the key %s, and gragas release writes no such key", PackageFile, word(key))
		}
	}
	for _, key := range canon.SortedKeys(want) {
		text, ok := got[key].(canon.String)
		if !ok || text != want[key] {
			return refuse(NotInstallable, "the release's %s does not state the release's own %s", PackageFile, key)
		}
	}
	return nil
}

// leftOutAnywhere are the names an installer leaves out of a package at any
// depth, in small letters. A "*" stands for any text, as in named.
func leftOutAnywhere() []string {
	return []string{
		".ds_store", ".*.swp", "*.orig", "npm-debug.log", ".npmrc", ".npmignore", ".gitignore", "._*",
		".hg", ".svn", "cvs", ".wafpickle-*", ".lock-wscript", "build/config.gypi", "archived-packages",
		"node_modules", ".git",
	}
}

// refusedAtRoot are the names no release has at its root, in small letters: the
// lock files, and the file an installer builds a package from.
func refusedAtRoot() []string {
	return []string{"pnpm-lock.yaml", "yarn.lock", "bun.lockb", "package-lock.json", "npm-shrinkwrap.json", "binding.gyp"}
}

// leftOut is the name of the two lists that at has, in any letter case, as a
// file or as a folder above it; "" for none.
func leftOut(at string) string {
	steps := strings.Split(strings.ToLower(at), "/")
	if slices.Contains(refusedAtRoot(), steps[0]) {
		return steps[0]
	}
	for _, name := range leftOutAnywhere() {
		n := strings.Count(name, "/") + 1
		for i := 0; i+n <= len(steps); i++ {
			if named(name, strings.Join(steps[i:i+n], "/")) {
				return name
			}
		}
	}
	return ""
}

// named says whether text is name, whose one "*" stands for any text.
func named(name, text string) bool {
	before, after, open := strings.Cut(name, "*")
	if !open {
		return text == name
	}
	return len(text) >= len(before)+len(after) && strings.HasPrefix(text, before) && strings.HasSuffix(text, after)
}

// summedFiles are the paths of the release folder at book, listed as list, that a
// tag holds, and read, which reads one of them held to the digest it was listed by.
func summedFiles(tree port.Tree, book model.Root, list List) (paths []string, read func(at string) ([]byte, error)) {
	sums := make(map[string]string, len(list.Files))
	paths = make([]string, 0, len(list.Files))
	for _, f := range list.Files {
		if unsummed(f.Path) {
			continue // no tag holds it
		}
		sums[f.Path] = f.Digest
		paths = append(paths, f.Path)
	}
	return paths, func(at string) ([]byte, error) {
		data, err := tree.ReadWithin(book, at, MaxFile, port.AnyName)
		if err != nil {
			return nil, readFault(at, err, FileNotPlain)
		}
		if digest.Hex(data) != sums[at] {
			return nil, SinceWalk(at, true, true)
		}
		return data, nil
	}
}
