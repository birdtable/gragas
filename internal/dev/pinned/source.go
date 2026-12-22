package pinned

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SourceExt ends the name of the folder, beside a source's releases, that
// holds the source trees of its built releases.
const SourceExt = ".source"

// CommitFile holds one line: the full name of the commit the pinned release's
// tag points at. The pin holds the release's content hash alone, so a tag moved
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

// SourceWhole is the empty file pin-place writes beside SourceDir once the
// tree in it is whole, so a run cut short is never read.
func (r Release) SourceWhole() string { return r.SourceDir() + ".whole" }

// Built says whether the release is a built one, which holds BundleFile in
// place of the rulebook's source files.
func (r Release) Built() (bool, error) {
	_, err := os.Lstat(filepath.Join(r.Dir, BundleFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the release's %s: %w", BundleFile, err)
	}
	return true, nil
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
	_, err = os.Lstat(r.SourceWhole())
	if err == nil {
		return dir, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the source of release %s: %w", r.Pin.Version, err)
	}
	return "", fmt.Errorf("the source of release %s is not at %s: run %s", r.Pin.Version, dir, FetchLine)
}
