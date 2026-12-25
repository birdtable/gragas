package git

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A versions folder is a source that is a path holding no git dir: its
// folder <path>/<version>/ is a release, as gragas release writes it, and
// nothing is a tag, so nothing states its fingerprint. Fetch copies the folder
// into the releases cache with go-files' CopyTree, which follows no link, and
// the caller computes the fingerprint of the copy and shows it, or holds it to
// the content hash it was given. A path that is itself one release is no
// source: a release is named by the folder's path and a version, never by the
// path of one release.

// treePrefix opens the name of the folder a versions folder's release is
// placed in, below the source's folder of the cache: "tree-" and the version,
// so it is never a commit's name, which is hex digits.
const treePrefix = "tree-"

// versionsFolder says whether the source at src is a versions folder: a path,
// not a URL, that is a folder holding no .git and no HEAD, so it is no git dir
// and no work tree, asked for a tag that names a version. A path that is not there is not one, and Fetch refuses it
// as a git source is refused.
func versionsFolder(say func(string) string, from string, src, tag value) (bool, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return false, nil
	}
	if _, err := versionOf(nil, tag); err != nil {
		// a tag that names no version is a git tag, and git's refusals answer it
		return false, nil
	}
	return folderSource(say, from, src)
}

// folderSource says whether the path at src, not a URL, is a folder holding no
// .git and no HEAD, so a versions folder and no git dir or work tree. A path
// that cannot be looked at is an error matching port.ErrSourceUnread.
func folderSource(say func(string) string, from string, src value) (bool, error) {
	info, err := os.Lstat(src.text)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, marked{fmt.Errorf("the source %s could not be read: %w", clip(say, []byte(from)), err), port.ErrSourceUnread}
	case !info.IsDir():
		return false, nil
	}
	for _, name := range []string{".git", "HEAD"} {
		switch _, err := os.Lstat(filepath.Join(src.text, name)); {
		case err == nil:
			return false, nil
		case !errors.Is(err, fs.ErrNotExist):
			return false, marked{fmt.Errorf("the source %s could not be read: %w", clip(say, []byte(from)), err), port.ErrSourceUnread}
		}
	}
	return true, nil
}

// versionOf is the version a tag names, the tag "v" and major.minor.patch as
// model.ParseReleaseVersion reads it.
func versionOf(say func(string) string, tag value) (string, error) {
	v, ok := strings.CutPrefix(tag.text, "v")
	if !ok {
		return "", fmt.Errorf("a release of a versions folder is named v and a version major.minor.patch, and %q is not", clip(say, []byte(tag.text)))
	}
	if _, err := model.ParseReleaseVersion(v); err != nil {
		return "", fmt.Errorf("a release of a versions folder is named v and a version major.minor.patch, and %q is not", clip(say, []byte(tag.text)))
	}
	return v, nil
}

// treeFolder is the folder of the cache a versions folder's release is placed
// in, and the cache's own folder.
func (g *Git) treeFolder(src value, version string) (folder, rels string, err error) {
	if g.cfg.Releases == "" {
		return "", "", errors.New("the adapter was made with no releases cache, so nothing can be fetched")
	}
	r, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return "", "", fmt.Errorf("the releases cache: %w", err)
	}
	sum := digest.Sum([]byte(src.text))
	return filepath.Join(r.text, hex.EncodeToString(sum[:16]), treePrefix+version), r.text, nil
}

// fetchFolder places the release at <src>/<version>/ in the releases cache,
// in a folder of its own that replaces the one a fetch before it placed, so a
// folder changed since is the folder the cache holds. The path is refused
// when it is itself one release, when it holds no folder of the version, or
// when the version's folder is a link; what it holds is copied with no link
// followed, and each link in it is made again as it is, for the caller to refuse.
func (g *Git) fetchFolder(_ context.Context, from string, src value, tag value) (_ model.Root, err error) {
	version, err := versionOf(g.cfg.Say, tag)
	if err != nil {
		return "", err
	}
	folder, rels, err := g.treeFolder(src, version)
	if err != nil {
		return "", err
	}
	switch _, err := os.Lstat(filepath.Join(src.text, "rulebook.json")); {
	case err == nil:
		return "", fmt.Errorf("%s is itself one release, and a release is named by the path of a versions folder and a version: give the folder that holds %s/", clip(g.cfg.Say, []byte(from)), version)
	case !errors.Is(err, fs.ErrNotExist):
		return "", g.failed("the source "+from+" could not be read", err)
	}
	at := filepath.Join(src.text, version)
	switch info, err := os.Lstat(at); {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%s holds no folder %s: a versions folder holds one folder for each release, named by its version", clip(g.cfg.Say, []byte(from)), version)
	case err != nil:
		return "", g.failed("the folder "+at+" could not be read", err)
	case !info.IsDir():
		return "", fmt.Errorf("%s is not a folder: a release of a versions folder is a folder named by its version", at)
	}
	from2, err := os.OpenRoot(at)
	if err != nil {
		return "", g.failed("the folder "+at+" could not be opened", err)
	}
	defer func() { err = errors.Join(err, from2.Close()) }()
	cache, err := g.openCache(rels)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, cache.Close()) }()
	name := filepath.Base(filepath.Dir(folder))
	if err := g.copyFolder(cache, name, folder, from2); err != nil {
		return "", err
	}
	return model.Root(folder), nil
}

// fetchedFolder answers the folder fetchFolder placed for the tag of src, from
// the releases cache alone, and port.ErrNotFetched when it placed none or the
// folder is empty.
func (g *Git) fetchedFolder(from string, src value, tag value) (model.Root, error) {
	version, err := versionOf(g.cfg.Say, tag)
	if err != nil {
		return "", err
	}
	folder, _, err := g.treeFolder(src, version)
	if err != nil {
		return "", err
	}
	if there, err := g.filled(folder); err != nil {
		return "", err
	} else if !there {
		return "", fmt.Errorf("%w: the release %s of %s has no folder in the cache", port.ErrNotFetched, version, clip(g.cfg.Say, []byte(from)))
	}
	return model.Root(folder), nil
}

// placedTree is whether the part of a placed folder's path below its source's
// folder is a versions folder's: "tree-" and a version.
func placedTree(name string) bool {
	v, ok := strings.CutPrefix(name, treePrefix)
	if !ok {
		return false
	}
	_, err := versionOf(nil, value{text: "v" + v})
	return err == nil
}

// cachedFolder is fetchedFolder for a source that is a versions folder, and
// false for any other, which the git cache answers. A versions folder that is
// not fetched is port.ErrNotFetched, as a tag that is not fetched is, and a
// source that is not one is never answered here.
func (g *Git) cachedFolder(from string, src value, tag value) (model.Root, bool, error) {
	folder, err := versionsFolder(g.cfg.Say, from, src, tag)
	if err != nil || !folder {
		return "", false, err
	}
	root, err := g.fetchedFolder(from, src, tag)
	if err != nil {
		return "", false, err
	}
	return root, true, nil
}

// fetchedFolderSource is fetchFolder for a source that is a versions folder,
// and false for any other, which the git transport fetches.
func (g *Git) fetchedFolderSource(ctx context.Context, from string, src value, tag value) (model.Root, bool, error) {
	folder, err := versionsFolder(g.cfg.Say, from, src, tag)
	if err != nil || !folder {
		return "", false, err
	}
	root, err := g.fetchFolder(ctx, from, src, tag)
	return root, err == nil, err
}
