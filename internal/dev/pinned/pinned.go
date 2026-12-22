// Package pinned finds the rulebook release the repository's own pin names,
// in the releases folder of the clone, for the gate's tests and gragas-dev:
// task tools places it there (gragas-dev pin-place), and Book reads it,
// writes nothing and reaches no network. The folder is inside the clone, not
// the account's cache, so a test's isolated home and cache never hide it,
// unless ReleasesVar names another (Folder).
package pinned

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/treepin"
	"github.com/birdtable/gragas/internal/model"
)

// PinFile is the repository's pin, relative to its root.
const PinFile = ".gragas/pin.json"

// Releases is the clone's releases folder, relative to its root: the
// releases cache gragas-dev pin-place fetches into, in the layout the git
// adapter places (<16 hex of the source>/<commit>/).
const Releases = ".tools/releases"

// ReleasesVar names a folder that holds the releases in place of the clone's
// Releases: for a clone on a disk whose owner the releases cache's trust walk
// refuses, as a hosted Windows runner's D:\, which the walk judges above the
// cache as it judges every folder (internal/host/git, privateRoot). The folder
// it names is walked as the clone's is, and refused as it is. Folder is its one
// reader.
const ReleasesVar = "GRAGAS_DEV_RELEASES"

// Folder is the releases folder of the clone at root, with environ the
// environment the program was started with, as main reads it and a test's
// isolation hands it (cli.config.3): the folder ReleasesVar names when it is
// set, else Releases below root. A value that is not an absolute, clean path
// is refused, naming the variable, and never joined to root. It is the one
// place ReleasesVar is read: pin-place fetches into the folder it answers,
// and pin-check, Book and the gate's tests read it.
func Folder(root string, environ []string) (string, error) {
	return folderOf(root, lookup(environ, ReleasesVar))
}

// lookup is the value of name in environ, its last entry as a process's own
// environment takes it, and "" when environ holds none.
func lookup(environ []string, name string) string {
	v := ""
	for _, kv := range environ {
		if s, ok := strings.CutPrefix(kv, name+"="); ok {
			v = s
		}
	}
	return v
}

// folderOf is Folder with set as ReleasesVar's value. A value is taken in the
// system's own form, a / read as the separator, so a runner may write it from
// a folder go names and a / after it; clean means filepath.Clean leaves that
// form as it is.
func folderOf(root, set string) (string, error) {
	if set == "" {
		return filepath.Join(root, filepath.FromSlash(Releases)), nil
	}
	dir := filepath.FromSlash(set)
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return "", fmt.Errorf("%s is %q, which is not an absolute, clean path: name the releases folder by its whole path, or unset it for %s", ReleasesVar, set, Releases)
	}
	return dir, nil
}

// FetchLine is the one line that places the release, which every refusal
// of Book names.
const FetchLine = "task tools (or go run ./cmd/gragas-dev pin-place)"

// The caps of the walk, the git adapter's own for a release.
const (
	entries = 20_000
	bytes   = 256 << 20
)

// Release is the pin of the repository at root and the folder of its
// release in the clone's releases folder.
type Release struct {
	Pin model.Pin
	// Dir is the release's folder: it holds rulebook/ and presets/.
	Dir string
	// Releases is the releases folder Dir was found in (Folder).
	Releases string
	// Commit is the line of CommitFile, "" when the repository has none.
	Commit string
}

// Named is how a refusal of rels, the releases folder of the clone at root,
// says where that folder came from: "" for the clone's own, and the variable's
// name for the one ReleasesVar names, so a folder the walk refuses there is
// never taken for the clone's.
func Named(root, rels string) string {
	if rels == filepath.Join(root, filepath.FromSlash(Releases)) {
		return ""
	}
	return fmt.Sprintf(" into %s, the folder %s names", rels, ReleasesVar)
}

// Pin reads the repository's pin at root, which must name a release.
func Pin(root string) (model.Pin, error) {
	data, err := fs.ReadFile(os.DirFS(root), PinFile)
	if err != nil {
		return model.Pin{}, fmt.Errorf("the repository's pin: %w", err)
	}
	pin, err := project.ParsePin(&hostfs.Tree{}, PinFile, data)
	if err != nil {
		return model.Pin{}, fmt.Errorf("parse the repository's pin: %w", err)
	}
	if pin.Version == "" || pin.ContentHash == "" {
		return model.Pin{}, fmt.Errorf("%s names no release with a content_hash, so no pinned rulebook is read", PinFile)
	}
	return pin, nil
}

// Book is the release the pin at root names, found in the clone's releases
// folder (Folder) by its content hash: BookIn of that folder.
func Book(root string, environ []string) (Release, error) {
	rels, err := Folder(root, environ)
	if err != nil {
		return Release{}, err
	}
	return BookIn(root, rels)
}

// BookIn is the release the pin at root names, found in the releases folder
// rels by its content hash: of the folders placed there, the one whose tree
// sums to the pin's content_hash. None is an error naming FetchLine, so a
// test that reads it is red, never skipped. Nothing is written. A test that
// places a release of its own names its folder here, so ReleasesVar never
// sends it to the clone's.
func BookIn(root, rels string) (Release, error) {
	pin, err := Pin(root)
	if err != nil {
		return Release{}, err
	}
	commit, err := Commit(root)
	if err != nil {
		return Release{}, err
	}
	dirs, err := placed(rels)
	if err != nil {
		return Release{}, err
	}
	var seen []string
	for _, dir := range dirs {
		sum, err := treepin.Tree(dir, entries, bytes)
		if err != nil {
			return Release{}, fmt.Errorf("sum the release folder %s: %w", dir, err)
		}
		if sum == pin.ContentHash {
			return Release{Pin: pin, Dir: dir, Releases: rels, Commit: commit}, nil
		}
		seen = append(seen, sum)
	}
	if len(seen) == 0 {
		return Release{}, fmt.Errorf("release %s of %s is not in %s: run %s", pin.Version, pin.Rulebook, rels, FetchLine)
	}
	return Release{}, fmt.Errorf("no folder of %s has the content hash %s that %s pins for release %s (found %v): run %s", rels, pin.ContentHash, PinFile, pin.Version, seen, FetchLine)
}

// placed is every release folder below rels, <source>/<commit>, in name
// order; a missing rels holds none.
func placed(rels string) ([]string, error) {
	sources, err := os.ReadDir(rels)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rels, err)
	}
	var out []string
	for _, s := range sources {
		if ext := filepath.Ext(s.Name()); !s.IsDir() || ext == ".git" || ext == SourceExt {
			continue
		}
		commits, err := os.ReadDir(filepath.Join(rels, s.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rels, err)
		}
		for _, c := range commits {
			if c.IsDir() {
				out = append(out, filepath.Join(rels, s.Name(), c.Name()))
			}
		}
	}
	slices.Sort(out)
	return out, nil
}
