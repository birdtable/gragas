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

// Versions answers the versions of a source, sorted by number, with one note
// for each entry it leaves out. A versions folder's are its subfolders named
// major.minor.patch. A git source at a path has its tags listed in its git
// dir, held as a fetch holds it, and each tag named v and major.minor.patch
// is a version. A git source at a URL, or a bare repository, is refused,
// naming the call it waits for and the form to give instead, a version
// stated as `gragas init --version 1.2.3` and `gragas upgrade --version
// 1.2.3` take it.
func (g *Git) Versions(ctx context.Context, from string) ([]string, []string, error) {
	src, err := parseSource(from)
	if err != nil {
		return nil, nil, err
	}
	folder, err := g.isFolder(from, src)
	if err != nil {
		return nil, nil, err
	}
	if !folder {
		return g.tagVersions(ctx, from)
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

// tagVersions is Versions of a git source. A path's git dir is held as a
// fetch holds it, so git runs in no folder another account owns, and never
// looks past it for another, before go-gitrun's Tags lists it. A URL waits
// for a listing over the transport pairs a fetch runs with, and a bare
// repository for a Tags that reads one by its git dir: go-gitrun v0.4.0 has
// neither, so each is refused, naming the call and the version form.
func (g *Git) tagVersions(ctx context.Context, from string) ([]string, []string, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return nil, nil, versionsWait(from, "a listing of a URL's tags over the transport pairs of its fetch")
	}
	gitDir, err := g.holdSource(ctx, from)
	if err != nil {
		return nil, nil, err
	}
	if filepath.Base(gitDir) != ".git" {
		return nil, nil, versionsWait(from, "a listing of a bare repository's tags by its git dir")
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, nil, err
	}
	tags, err := r.Tags(ctx, gitDir)
	if err != nil {
		return nil, nil, g.answer("git for-each-ref of the source failed", err)
	}
	var versions, notes []string
	for _, t := range tags {
		v, err := versionOf(value{text: t.Name})
		if err != nil {
			notes = append(notes, fmt.Sprintf("the tag %s is no version tag (v and major.minor.patch) and is left out", clip([]byte(t.Name))))
			continue
		}
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return versionLess(versions[i], versions[j]) })
	return versions, notes, nil
}

// versionsWait is the *Refused of a git source whose versions wait for
// platform's call: the version is named instead.
func versionsWait(from, call string) error {
	r, err := model.NewRefusal(model.Refused,
		fmt.Sprintf("the versions of the git source %s are not listed: they wait for platform: %s", clip([]byte(from)), call), nil,
		"name the version, as gragas init --version 1.2.3 or gragas upgrade --version 1.2.3")
	if err != nil {
		return fmt.Errorf("make the versions refusal: %w", err)
	}
	return &Refused{r}
}

// isFolder says whether from is a versions folder: a path, never a URL.
func (g *Git) isFolder(from string, src value) (bool, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return false, nil
	}
	return folderSource(from, src)
}

// number is the whole number s spells, 0 for one that is none: a version
// folder's parts were read as digits before.
func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// versionLess orders two major.minor.patch versions by number.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		if x, y := number(pa[i]), number(pb[i]); x != y {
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
	return g.placedBy(ctx, from, tag, g.fetch)
}

// Held answers what Release placed, from the releases cache alone.
func (g *Git) Held(ctx context.Context, from, version string) (model.Placed, error) {
	tag, err := tagOfVersion(version)
	if err != nil {
		return model.Placed{}, err
	}
	return g.placedBy(ctx, from, tag, g.fetched)
}

// placedBy is the root get answers for the tag, with what the source says of it.
func (g *Git) placedBy(ctx context.Context, from, tag string, get func(context.Context, string, string) (model.Root, error)) (model.Placed, error) {
	root, err := get(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	return g.heldOf(ctx, from, tag, root)
}

func (g *Git) heldOf(ctx context.Context, from, tag string, root model.Root) (model.Placed, error) {
	info, err := g.tagInfo(ctx, from, tag)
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
	b, err := readWithdrawnFile(src.text)
	if err != nil {
		return model.TipFile{}, err
	}
	return model.TipFile{Bytes: b}, nil
}

// readWithdrawnFile is the plain file withdrawn.yaml of the folder dir, read
// through a root so that it cannot lead out of dir, at most maxWithdrawn bytes of
// it; one that is no plain file is the error matching fs.ErrNotExist, and one
// of more bytes is an error.
func readWithdrawnFile(dir string) (b []byte, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open the versions folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(WithdrawnFile)
	if err != nil {
		return nil, fmt.Errorf("open %s of the versions folder: %w", WithdrawnFile, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %s of the versions folder: %w", WithdrawnFile, err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s of the versions folder is no plain file: %w", WithdrawnFile, fs.ErrNotExist)
	}
	b, err = io.ReadAll(io.LimitReader(f, maxWithdrawn+1))
	if err != nil {
		return nil, fmt.Errorf("read %s of the versions folder: %w", WithdrawnFile, err)
	}
	if len(b) > maxWithdrawn {
		return nil, errors.New(WithdrawnFile + " of the versions folder holds more than " + strconv.Itoa(maxWithdrawn) + " bytes")
	}
	return b, nil
}

// Readers is this adapter as both ports a release is read through.
func (g *Git) Readers() port.Readers { return port.Readers{Medium: g, Remote: g} }
