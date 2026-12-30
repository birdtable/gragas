package git

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// maxArchive is the most a release's tar may weigh: the most a release may
// hold (releaseBytes) and 64 MiB beside it, for a header and the padding of
// each of releaseEntries files, so no release the size cap lets through is
// refused. A rulebook with its plugin modules is some 150 MiB. The tar is
// written to a file of the work folder and read from there, so memory does
// not grow with it. A release file may pass the 4 MiB a listing or one blob
// read may print (a plugin module does), so a release is unpacked from one
// tar of its commit, never file by file.
const maxArchive = releaseBytes + 64<<20

// exportAttrs are the attributes by which git archive writes a tree other
// than the commit's own: export-ignore leaves a path out, export-subst
// rewrites a file's content. A release whose tree names either, in any
// .gitattributes, set, unset or in a macro, is refused before anything is
// unpacked, so the files placed are the tagged tree's.
func exportAttrs() []string { return []string{"export-ignore", "export-subst"} }

// asListed is the place's info/attributes, which git reads before any
// .gitattributes of a tree: no file of the release is converted on its way into
// the tar, whatever the release's own attributes ask of a work tree and
// whatever line end the system writes, and none is left out of it, so placeTar
// sees each entry of the tree. An encoding and a filter are made unspecified
// with a !, since git takes no unset encoding.
const asListed = "* -text -ident -export-ignore -export-subst !filter !working-tree-encoding\n"

// verbInitPlace makes the place: an empty repository with a work tree,
// which gitrun's Archive runs in. It is made in the run's own work folder
// and holds no object; its alternates file names the cache's objects.
func verbInitPlace() verb {
	return verb{v: gitrun.Verb{Name: "init-place", Args: words("init", "-q"), Max: maxStdout,
		Writes: true, NoAccount: true}}
}

// noExportAttrs refuses a release whose tree carries an export attribute:
// each .gitattributes among files, read from repo, the cache's bare
// repository, by object name, is looked through for exportAttrs, and the
// first found is refused, naming the attribute and the file.
func (g *Git) noExportAttrs(ctx context.Context, repo string, files []entry) error {
	for _, f := range files {
		if f.link || f.gitlink || path.Base(f.path) != ".gitattributes" {
			continue
		}
		if f.size > maxListing {
			return releaseRefused(fmt.Sprintf("the release's %s is %d bytes, past the %d an attributes file may weigh", f.path, f.size, maxListing))
		}
		data, err := g.run(ctx, repo, verbCacheBlob(), input{}, f.oid)
		if err != nil {
			return g.answer("git cat-file of a release's attributes failed", err)
		}
		for _, a := range exportAttrs() {
			if bytes.Contains(data, []byte(a)) {
				return releaseRefused(fmt.Sprintf("the release's %s names %s, by which git archive writes a tree other than the tag's", f.path, a))
			}
		}
	}
	return nil
}

// releaseRefused is the *Refused of a release whose tar would not be, or is
// not, its tree.
func releaseRefused(observed string) error {
	return notUnpacked(observed, "tag a release whose tree git archive writes as it is: no export-ignore or export-subst attribute, and no link")
}

// releaseTooBig is the *Refused of a release past a cap of its tree.
func releaseTooBig(observed string) error {
	return notUnpacked(observed, "tag a release that holds less: take out of its tree the files and plugin modules it does not need")
}

// notUnpacked is the *Refused of a release that is not unpacked, with its
// next step.
func notUnpacked(observed, next string) error {
	r, err := model.NewRefusal(model.Refused, observed+", so nothing is fetched", nil, next)
	if err != nil {
		return fmt.Errorf("make the release refusal: %w", err)
	}
	return &Refused{r}
}

// placeFiles is unpack's write of a fetch: archiveFiles writes commit's files,
// and holdPlaced holds each once it is placed.
func (g *Git) placeFiles(ctx context.Context, w work, repo string, commit value, files []entry) func(*os.Root, string) error {
	return func(made *os.Root, dir string) error {
		if err := g.archiveFiles(ctx, w, repo, commit, made, files); err != nil {
			return err
		}
		return g.holdPlaced(ctx, w, repo, dir, files)
	}
}

// archiveFiles writes commit's regular files into root, the fresh folder
// unpack made, from one tar gitrun's Archive makes in a place: a repository
// with a work tree in w, whose alternates name repo's objects, so the
// commit is read from the cache and nothing is fetched again. The tar is kept
// in a file of w, and placeTar holds each entry of it to files before it is
// written. A listing past releaseBytes is refused before the tar is made.
func (g *Git) archiveFiles(ctx context.Context, w work, repo string, commit value, root *os.Root, files []entry) (err error) {
	if err := withinRelease(files); err != nil {
		return err
	}
	// runner answers for a setting gitrun starts no git at; Archive itself
	// runs without the account's home
	if _, err := g.runner(ctx); err != nil {
		return err
	}
	place, err := g.place(ctx, w, repo)
	if err != nil {
		return err
	}
	top, err := os.OpenRoot(w.dir)
	if err != nil {
		return g.failed("the release's tar could not be kept", err)
	}
	defer func() { err = errors.Join(err, top.Close()) }()
	tarball, err := confine.Open(top, "release.tar", os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return g.failed("the release's tar could not be kept", err)
	}
	defer func() { err = errors.Join(err, tarball.Close()) }()
	if err := g.archiving.Archive(ctx, place, commit.text, tarball, maxArchive); err != nil {
		return g.answer("git archive of the release failed", err)
	}
	if _, err := tarball.Seek(0, io.SeekStart); err != nil {
		return g.failed("the release's tar could not be read", err)
	}
	return g.placeTar(root, tarball, files)
}

// withinRelease is nil where a listing is at most releaseEntries files that
// hold at most releaseBytes together, and else the refusal, with what the
// release holds and the bound. The sum stops at the largest int64: a listed
// size has up to 18 digits.
func withinRelease(files []entry) error {
	if len(files) > releaseEntries {
		return releaseTooBig(fmt.Sprintf("the release holds %d files, more than the %d a release may hold", len(files), releaseEntries))
	}
	var held int64
	for _, f := range files {
		held += min(f.size, math.MaxInt64-held)
	}
	if held > releaseBytes {
		return releaseTooBig(fmt.Sprintf("the release holds %d bytes of files, more than the %d MiB a release may hold", held, releaseBytes>>20))
	}
	return nil
}

// placeTar writes the regular files of the tar r into root, each entry held
// first: a directory or a regular file and nothing else (git's pax header of
// the commit is read past), a name go-files' confine.Local takes as clean
// and inside, each file once, written by confine.Open, which follows no
// link. The files written must be files, a listing of the commit's regular
// files, each at its size, and no other: a tar that differs from the tree is
// refused. Each is written executable or not as the listing says, so the
// mode is the tag's tree's, never the tar's.
func (g *Git) placeTar(root *os.Root, r io.Reader, files []entry) error {
	listed := make(map[string]entry, len(files))
	for _, f := range files {
		listed[f.path] = f
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return g.failed("git archive printed what it does not print", err)
		}
		if err := g.placeEntry(root, h, tr, listed); err != nil {
			return err
		}
	}
	if left := slices.Sorted(maps.Keys(listed)); len(left) > 0 {
		return releaseRefused(fmt.Sprintf("the release's tar leaves out %q, which the tag's tree lists", left[0]))
	}
	return nil
}

// holdPlaced holds the files placed in the folder dir to files, the listing
// they were placed by: git names the object of each file's bytes, in repo and
// so by its hash, and a file whose object is not the listed one is refused.
func (g *Git) holdPlaced(ctx context.Context, w work, repo, dir string, files []entry) error {
	if len(files) == 0 {
		return nil
	}
	if strings.ContainsAny(dir, "\r\n") {
		return g.failed("the placed files could not be read", fmt.Errorf("%q holds a line end", dir))
	}
	var paths strings.Builder
	for _, f := range files {
		paths.WriteString(filepath.Join(dir, filepath.FromSlash(f.path)) + "\n")
	}
	out, err := g.run(ctx, repo, verbPlaced(), input{stdin: []byte(paths.String()), hooks: w.hooks})
	if err != nil {
		return g.answer("git hash-object of the placed files failed", err)
	}
	names := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(names) != len(files) {
		return g.failed("git hash-object printed what it does not print", fmt.Errorf("%d names for %d files", len(names), len(files)))
	}
	for i, f := range files {
		if names[i] != f.oid.text {
			return releaseRefused(fmt.Sprintf("the release's tar holds %q with other bytes than the tag's tree lists", f.path))
		}
	}
	return nil
}

// placeEntry places the tar entry h, whose content tr reads, as placeTar
// says: a folder made, a listed file written and struck from listed, git's pax header read past, and anything else refused.
func (g *Git) placeEntry(root *os.Root, h *tar.Header, tr io.Reader, listed map[string]entry) error {
	switch h.Typeflag {
	case tar.TypeXGlobalHeader:
		return nil
	case tar.TypeDir:
		name, err := tarName(strings.TrimSuffix(h.Name, "/"))
		if err != nil {
			return err
		}
		if err := root.MkdirAll(name, 0o755); err != nil {
			return g.failed("the releases cache could not be written", err)
		}
		return nil
	case tar.TypeReg:
		name, err := tarName(h.Name)
		if err != nil {
			return err
		}
		f, ok := listed[h.Name]
		if !ok {
			return releaseRefused(fmt.Sprintf("the release's tar holds %q, which the tag's tree does not list as a file", h.Name))
		}
		delete(listed, h.Name)
		if h.Size != f.size {
			return releaseRefused(fmt.Sprintf("the release's tar holds %q at %d bytes, and the tag's tree lists %d bytes", h.Name, h.Size, f.size))
		}
		return g.writeEntry(root, name, f.exec, tr, h.Size)
	default:
		return releaseRefused(fmt.Sprintf("the release's tar holds %q of type %q, which is no file and no folder (a link is not written)", h.Name, string(h.Typeflag)))
	}
}

// tarName is an entry's name in this system's form, once go-files'
// confine.Local holds it clean, relative and inside: an absolute name, a ..
// and every other name that could leave the folder is refused.
func tarName(name string) (string, error) {
	local, err := confine.Local(name)
	if err != nil || local == "." {
		return "", releaseRefused(fmt.Sprintf("the release's tar holds the name %q, which is not a clean name inside the release", name))
	}
	return local, nil
}

// writeEntry writes size bytes of r to name in root, a new file, by
// go-files' confine.Open, which follows no link at any component and opens
// no file a second name holds. The file must not be there.
func (g *Git) writeEntry(root *os.Root, name string, exec bool, r io.Reader, size int64) (err error) {
	if d := filepath.Dir(name); d != "." {
		if err := root.MkdirAll(d, 0o755); err != nil {
			return g.failed("the releases cache could not be written", err)
		}
	}
	// each mode is the open's own permission, never a helper's argument
	var out *os.File
	if exec {
		out, err = confine.Open(root, name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	} else {
		out, err = confine.Open(root, name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	}
	if err != nil {
		return g.failed("the releases cache could not be written", err)
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	n, err := io.Copy(out, io.LimitReader(r, size))
	if err == nil && n != size {
		err = fmt.Errorf("%q is %d bytes, and its header says %d", name, n, size)
	}
	if err != nil {
		return g.failed("the releases cache could not be written", err)
	}
	return nil
}

// place makes the repository Archive runs in, in w: git init with a work
// tree, then two files of its own: alternates, naming repo's objects, so the
// place reads the cache's commit and holds none, and info/attributes, asListed.
func (g *Git) place(ctx context.Context, w work, repo string) (_ string, err error) {
	top, err := os.OpenRoot(w.dir)
	if err != nil {
		return "", g.failed("the place of the release could not be made", err)
	}
	defer func() { err = errors.Join(err, top.Close()) }()
	if err := private(top, "place"); err != nil {
		return "", g.failed("the place of the release could not be made", err)
	}
	dir := filepath.Join(w.dir, "place")
	if _, err := g.run(ctx, dir, verbInitPlace(), input{hooks: w.hooks}); err != nil {
		return "", g.answer("git init of the place of the release failed", err)
	}
	for _, f := range []struct{ name, text string }{
		{filepath.Join("place", ".git", "objects", "info", "alternates"), filepath.Join(repo, "objects") + "\n"},
		{filepath.Join("place", ".git", "info", "attributes"), asListed},
	} {
		if err := placeFile(top, f.name, f.text); err != nil {
			return "", g.failed("the place of the release could not be made", err)
		}
	}
	return dir, nil
}

// placeFile writes text to name below top, a new file, by confine.Open.
func placeFile(top *os.Root, name, text string) error {
	if err := top.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return fmt.Errorf("make the folder of %s: %w", name, err)
	}
	out, err := confine.Open(top, name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("make %s: %w", name, err)
	}
	return writeAll(out, []byte(text))
}
