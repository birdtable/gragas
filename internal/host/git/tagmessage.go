package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// tagOnly is the fetch verb v, one transport's fetch of a tag, made to ask a
// host for the tag and its commit with no folder and no file of it:
// --filter=tree:0 before the end of its options. A server that takes no filter
// sends the whole tag, and git says so and goes on. A path on this machine is
// asked for the whole tag: git keeps what a filter left out under the source's
// name, takes none that starts with /, and would refuse the fetch. Every other
// word, pair and pin of v stays as it is, so every object that comes is
// checked.
func tagOnly(v verb) verb {
	if !slices.Contains(v.v.Transports, "file") {
		args := slices.Clone(v.v.Args)
		v.v.Args = slices.Insert(args, len(args)-3, gitrun.Word("--filter=tree:0"))
	}
	v.v.Name = strings.Replace(v.v.Name, "fetch-tag", "fetch-message", 1)
	return v
}

// Tag asks the source for what the tag of version says. from is judged and
// reached as Release judges and reaches it (parseSource, transport), with the
// same login and the same deadline. The tag is fetched alone (tagOnly) into a
// repository of the run's own, in a work folder apart from the releases cache
// and the source, and the work folder is removed at every end. Only the tag
// and the name of its commit are read there: a filtered repository would ask
// the source again for anything else.
func (g *Git) Tag(ctx context.Context, from, version string) (_ model.TagInfo, err error) {
	tag, err := tagOfVersion(g.cfg.Say, version)
	if err != nil {
		return model.TagInfo{}, err
	}
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return model.TagInfo{}, err
	}
	if folder, err := g.isFolder(from, src); err != nil {
		return model.TagInfo{}, err
	} else if folder {
		return g.folderTag(from, src, version)
	}
	t, err := parseTag(tag)
	if err != nil {
		return model.TagInfo{}, err
	}
	fetch, vals, err := g.transport(ctx, src)
	if err != nil {
		return model.TagInfo{}, err
	}
	var apart []string
	// a releases cache not made yet holds no folder to be apart from, and Tag
	// makes none; one that cannot be looked at is refused by newWork
	if _, err := os.Lstat(g.cfg.Releases); g.cfg.Releases != "" && !errors.Is(err, fs.ErrNotExist) {
		apart = append(apart, g.cfg.Releases)
	}
	if src.kind == kindPath {
		apart = append(apart, src.text)
	}
	w, err := newWork(g.cfg.Mounts, "", apart...)
	if err != nil {
		return model.TagInfo{}, g.failed("the folder the tag is read in could not be made", err)
	}
	defer g.done(w, &err)
	repo, err := g.tagRepo(ctx, w)
	if err != nil {
		return model.TagInfo{}, err
	}
	if err := g.fetchFrom(ctx, repo, w, remoteFetch{tagOnly(fetch), src, append(vals, t)}); err != nil {
		return model.TagInfo{}, err
	}
	ref, err := parseRev("refs/tags/" + t.text)
	if err != nil {
		return model.TagInfo{}, err
	}
	commit, err := g.cacheResolve(ctx, repo, ref)
	if err != nil {
		return model.TagInfo{}, err
	}
	return g.tagAt(ctx, repo, ref, commit)
}

// folderTag is Tag of a versions folder, which has no tag: the folder of
// version has to be there, and nothing in it is read.
func (g *Git) folderTag(from string, src value, version string) (model.TagInfo, error) {
	at := filepath.Join(src.text, version)
	switch info, err := os.Lstat(at); {
	case errors.Is(err, fs.ErrNotExist):
		return model.TagInfo{}, fmt.Errorf("%s holds no folder %s: a versions folder holds one folder for each release, named by its version", clip(g.cfg.Say, []byte(from)), version)
	case err != nil:
		return model.TagInfo{}, g.failed("the folder "+at+" could not be read", err)
	case !info.IsDir():
		return model.TagInfo{}, fmt.Errorf("%s is not a folder: a release of a versions folder is a folder named by its version", at)
	}
	return model.TagInfo{Folder: true}, nil
}

// tagRepo makes the bare repository Tag fetches into, in the work folder of w.
func (g *Git) tagRepo(ctx context.Context, w work) (string, error) {
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		return "", g.failed("the folder the tag is read in could not be opened", err)
	}
	if err := errors.Join(private(root, "tag.git"), root.Close()); err != nil {
		return "", g.failed("the folder the tag is read in could not be made", err)
	}
	repo := filepath.Join(w.dir, "tag.git")
	if _, err := g.run(ctx, repo, verbInit(), input{hooks: w.hooks}); err != nil {
		return "", g.answer("git init of the folder the tag is read in failed", err)
	}
	return repo, nil
}
