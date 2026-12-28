package pinned

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/host/treepin"
	"github.com/birdtable/gragas/internal/ordered"
)

// SourceExt ends the name of the folder, beside a source's releases, that
// holds the source trees of its built releases.
const SourceExt = ".source"

// CommitFile holds one line: the full name of the commit the pinned release's
// tag points at. FingerprintFile holds the tree's sum alone, so a tag moved
// onto the same bytes would otherwise change the source read; pin-place holds
// the tag to this line, and it changes together with the pin's version.
const CommitFile = ".gragas/pin-commit"

// Commit is the line of the CommitFile at root, "" when there is no file.
func Commit(root string) (string, error) {
	data, err := fs.ReadFile(os.DirFS(root), CommitFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("the pinned release's commit: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// SourceDir is where pin-place puts the source tree of a built release:
// <releases>/<source>.source/<commit>, with <commit> the one CommitFile names.
func (r Release) SourceDir() string {
	return filepath.Join(filepath.Dir(r.Dir)+SourceExt, r.Commit)
}

// SourceWhole is the file pin-place writes beside SourceDir once the tree in
// it is whole, holding that tree's SourceSum, so neither a run cut short nor a
// tree changed since is read.
func (r Release) SourceWhole() string { return r.SourceDir() + ".whole" }

// SourceSum is the sum of the tree in SourceDir, by the digest the release
// itself is summed with.
func (r Release) SourceSum() (string, error) {
	sum, err := treepin.Tree(r.SourceDir(), entries, bytes)
	if err != nil {
		return "", fmt.Errorf("sum the source of release %s: %w", r.Pin.Version, err)
	}
	return sum, nil
}

// Built says whether the release is a built one, a package, which holds
// format.RulebookFile at its root in place of the rulebook's source files.
func (r Release) Built() (bool, error) {
	info, err := os.Lstat(filepath.Join(r.Dir, format.RulebookFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the release's %s: %w", format.RulebookFile, err)
	case !info.Mode().IsRegular():
		return false, fmt.Errorf("the release's %s is no plain file", format.RulebookFile)
	}
	return true, nil
}

// ofPinsVersion is nil where the release states the pin's version, and else an
// error naming both files that change together: the fingerprint alone would
// find the release before a version raised in the pin.
func (r Release) ofPinsVersion() error {
	version, err := r.version()
	if err != nil {
		return fmt.Errorf("the release %s and %s name: %w", PinFile, FingerprintFile, err)
	}
	if version == r.Pin.Version {
		return nil
	}
	found := "a release that states no version"
	if version != "" {
		found = "release " + version
	}
	return fmt.Errorf("%s names release %s, and %s holds the fingerprint of %s: change the two together", PinFile, r.Pin.Version, FingerprintFile, found)
}

// version is the version the release states: a built one in
// format.RulebookFile, any other in format.IdentityFile of its rulebook folder.
func (r Release) version() (string, error) {
	built, err := r.Built()
	if err != nil {
		return "", err
	}
	file, parse := "rulebook/"+format.IdentityFile, ordered.ParseYAML
	if built {
		file, parse = format.RulebookFile, ordered.ParseStrict
	}
	data, err := fs.ReadFile(os.DirFS(r.Dir), file)
	if err != nil {
		return "", fmt.Errorf("read the release's version: %w", err)
	}
	doc, err := parse(data)
	if err != nil {
		return "", fmt.Errorf("the release's %s: %w", file, err)
	}
	top, ok := doc.(*ordered.Map)
	if !ok {
		return "", fmt.Errorf("the release's %s holds no members", file)
	}
	return top.Str("version"), nil
}

// Source is the folder that holds the rulebook's source the release is made
// of: the release's own for one that is not built, and SourceDir for a built
// one, which is an error naming FetchLine when it is not there.
func (r Release) Source() (string, error) {
	built, err := r.Built()
	if err != nil || !built {
		return r.Dir, err
	}
	if r.Commit == "" {
		return "", fmt.Errorf("release %s is a built one and %s names no commit, so no source is read", r.Pin.Version, CommitFile)
	}
	dir := r.SourceDir()
	placed, err := os.ReadFile(r.SourceWhole())
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the source of release %s is not at %s: run %s", r.Pin.Version, dir, FetchLine)
	}
	if err != nil {
		return "", fmt.Errorf("the source of release %s: %w", r.Pin.Version, err)
	}
	sum, err := r.SourceSum()
	if err != nil {
		return "", err
	}
	if sum != string(placed) {
		return "", fmt.Errorf("the source of release %s at %s is not the tree that was placed: run %s", r.Pin.Version, dir, FetchLine)
	}
	return dir, nil
}
