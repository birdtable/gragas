// Package pinned finds the rulebook release the repository's own pin names,
// in the releases folder of the clone, for the gate's tests and gragas-dev:
// task tools places it there (gragas-dev pin-place), and Book reads it,
// writes nothing and reaches no network. The folder is inside the clone, not
// the account's cache, so a test's isolated home and cache never hide it.
package pinned

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/treepin"
	"github.com/birdtable/gragas/internal/model"
)

// PinFile is the repository's pin, relative to its root.
const PinFile = ".gragas/pin.yaml"

// Releases is the clone's releases folder, relative to its root: the
// releases cache gragas-dev pin-place fetches into, in the layout the git
// adapter places (<16 hex of the source>/<commit>/).
const Releases = ".tools/releases"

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
// folder by its content hash: of the folders placed there, the one whose
// tree sums to the pin's content_hash. None is an error naming FetchLine,
// so a test that reads it is red, never skipped. Nothing is written.
func Book(root string) (Release, error) {
	pin, err := Pin(root)
	if err != nil {
		return Release{}, err
	}
	dirs, err := placed(filepath.Join(root, filepath.FromSlash(Releases)))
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
			return Release{Pin: pin, Dir: dir}, nil
		}
		seen = append(seen, sum)
	}
	if len(seen) == 0 {
		return Release{}, fmt.Errorf("release %s of %s is not in %s: run %s", pin.Version, pin.Rulebook, Releases, FetchLine)
	}
	return Release{}, fmt.Errorf("no folder of %s has the content hash %s that %s pins for release %s (found %v): run %s", Releases, pin.ContentHash, PinFile, pin.Version, seen, FetchLine)
}

// placed is every release folder below rels, <source>/<commit>, in name
// order; a missing rels holds none.
func placed(rels string) ([]string, error) {
	sources, err := os.ReadDir(rels)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Releases, err)
	}
	var out []string
	for _, s := range sources {
		if !s.IsDir() || filepath.Ext(s.Name()) == ".git" {
			continue
		}
		commits, err := os.ReadDir(filepath.Join(rels, s.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", Releases, err)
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
