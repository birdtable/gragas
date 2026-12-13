package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The storage medium: a source is a git repository or a versions folder, and
// *Git answers the port.Medium of either. It is the one place, beside Remote,
// that tells the two apart; the core reads a release through Medium alone.

// WithdrawnFile is the file of a source that lists what is withdrawn: at the
// tip of a git source's default branch, beside the versions of a folder.
const WithdrawnFile = "withdrawn.yaml"

// maxWithdrawn is the most bytes of the withdrawn file a folder is read to.
const maxWithdrawn = 1 << 20

var _ port.Medium = (*Git)(nil)

// Versions answers the versions of a versions folder, each a subfolder named
// major.minor.patch, sorted by number, with one note for each entry it leaves
// out. A source that is no versions folder is answered with the form to give:
// its tags are not listed here, so its version is named, as `gragas init
// --version 1.2.3` and `gragas upgrade --version 1.2.3` take it.
func (g *Git) Versions(_ context.Context, from string) ([]string, []string, error) {
	src, err := parseSource(from)
	if err != nil {
		return nil, nil, err
	}
	folder, err := g.isFolder(from, src)
	if err != nil {
		return nil, nil, err
	}
	if !folder {
		return nil, nil, errNamedVersion(from)
	}
	entries, err := os.ReadDir(src.text)
	if err != nil {
		return nil, nil, fmt.Errorf("the versions folder %s could not be read: %w", clip([]byte(from)), err)
	}
	var versions, notes []string
	for _, e := range entries {
		if e.Name() == WithdrawnFile {
			continue
		}
		if _, err := versionOf(value{text: "v" + e.Name()}); err != nil || !e.IsDir() {
			notes = append(notes, fmt.Sprintf("%s is no version folder (a folder named major.minor.patch) and is left out", clip([]byte(e.Name()))))
			continue
		}
		versions = append(versions, e.Name())
	}
	sort.Slice(versions, func(i, j int) bool { return versionLess(versions[i], versions[j]) })
	return versions, notes, nil
}

// isFolder says whether from is a versions folder: a path, never a URL.
func (g *Git) isFolder(from string, src value) (bool, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return false, nil
	}
	return folderSource(from, src)
}

// errNamedVersion is the refusal of a git source's Versions: its tags are not
// listed, so the version is named.
func errNamedVersion(from string) error {
	return fmt.Errorf("the versions of the git source %s are not listed: name the version, as gragas init --version 1.2.3 or gragas upgrade --version 1.2.3", clip([]byte(from)))
}

// versionLess orders two major.minor.patch versions by number.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// Release places the version of from and answers it with what the source
// says: a git tag's commit and message, nothing for a folder.
func (g *Git) Release(ctx context.Context, from, version string) (model.Placed, error) {
	tag, err := tagOfVersion(version)
	if err != nil {
		return model.Placed{}, err
	}
	root, err := g.Fetch(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	return g.heldOf(ctx, from, tag, root)
}

// Held answers what Release placed, from the releases cache alone.
func (g *Git) Held(ctx context.Context, from, version string) (model.Placed, error) {
	tag, err := tagOfVersion(version)
	if err != nil {
		return model.Placed{}, err
	}
	root, err := g.Fetched(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	return g.heldOf(ctx, from, tag, root)
}

func (g *Git) heldOf(ctx context.Context, from, tag string, root model.Root) (model.Placed, error) {
	info, err := g.TagInfo(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	return model.Placed{Root: root, Info: info}, nil
}

// tagOfVersion is the tag a version is released under, v and the version.
func tagOfVersion(version string) (string, error) {
	if _, err := versionOf(value{text: "v" + version}); err != nil {
		return "", fmt.Errorf("%q is no version, major.minor.patch", clip([]byte(version)))
	}
	return "v" + version, nil
}

// Withdrawn reads withdrawn.yaml of the source: beside the versions of a
// folder, at the tip of a git source's default branch. A folder is read where
// it lies and is never Cached.
func (g *Git) Withdrawn(ctx context.Context, from string) (model.TipFile, error) {
	src, err := parseSource(from)
	if err != nil {
		return model.TipFile{}, err
	}
	folder, err := g.isFolder(from, src)
	if err != nil {
		return model.TipFile{}, err
	}
	if !folder {
		return g.TipFile(ctx, from, WithdrawnFile)
	}
	f, err := os.Open(filepath.Join(src.text, WithdrawnFile))
	if err != nil {
		return model.TipFile{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return model.TipFile{}, err
	}
	if !st.Mode().IsRegular() {
		return model.TipFile{}, fmt.Errorf("%s of the versions folder is no plain file: %w", WithdrawnFile, fs.ErrNotExist)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxWithdrawn+1))
	if err != nil {
		return model.TipFile{}, err
	}
	if len(b) > maxWithdrawn {
		return model.TipFile{}, errors.New(WithdrawnFile + " of the versions folder holds more than " + strconv.Itoa(maxWithdrawn) + " bytes")
	}
	return model.TipFile{Bytes: b}, nil
}
