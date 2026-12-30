package git

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The storage medium: a source is a git repository or a versions folder, and
// *Git answers the port.Medium of either. It is the one place, beside Remote,
// that tells the two apart; the core reads a release through Medium alone.

// WithdrawnFile is the file of a source that lists what is withdrawn: at the
// tip of a git source's default branch, beside the versions of a folder.
const WithdrawnFile = "withdrawn.json"

// oldWithdrawnFile is a list in YAML: looked for where there is no
// WithdrawnFile, and never read.
const oldWithdrawnFile = "withdrawn.yaml"

// maxWithdrawn is the most bytes of the withdrawn file a folder is read to.
const maxWithdrawn = 1 << 20

var _ port.Medium = (*Git)(nil)

// Versions answers the versions of a source, sorted by number, with one note
// for each entry it leaves out. A versions folder's are its subfolders named
// major.minor.patch. A git source's are its tags named v and
// major.minor.patch: a URL's as its host advertises them, over the transport
// its fetch runs with, and a path's from its git dir, held as a fetch holds
// it, a work tree's or a bare repository's.
func (g *Git) Versions(ctx context.Context, from string) ([]string, []string, error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return nil, nil, err
	}
	folder, err := g.isFolder(from, src)
	if err != nil {
		return nil, nil, err
	}
	if !folder {
		return g.tagVersions(ctx, src)
	}
	entries, err := os.ReadDir(src.text)
	if err != nil {
		return nil, nil, fmt.Errorf("the versions folder %s could not be read: %w", clip(g.cfg.Say, []byte(from)), err)
	}
	versions, notes := folderVersions(g.cfg.Say, entries)
	slices.SortFunc(versions, versionCompare)
	return versions, notes, nil
}

// folderVersions is the versions among the entries of a versions folder, in
// their order, and one note for each entry that is none.
func folderVersions(say func(string) string, entries []fs.DirEntry) (versions, notes []string) {
	for _, e := range entries {
		if e.Name() == WithdrawnFile || e.Name() == oldWithdrawnFile {
			continue
		}
		if _, err := versionOf(say, value{text: "v" + e.Name()}); err != nil || !e.IsDir() {
			notes = append(notes, fmt.Sprintf("%q is no version folder (a folder named major.minor.patch) and is left out", clip(say, []byte(e.Name()))))
			continue
		}
		versions = append(versions, e.Name())
	}
	return versions, notes
}

// tagVersions is Versions of a git source. A URL's tags are listed by
// go-gitrun's RemoteRefsOf over the transport its fetch runs with (listing),
// which reads no configuration of the account's, and no repository is made.
// A path's git dir is held as a fetch holds it, so git runs in no folder
// another account owns and never looks past it for another, before its tags
// are listed: a work tree's by go-gitrun's Tags, and a bare repository's by
// its TagsOf, which reads it by its git dir alone.
func (g *Git) tagVersions(ctx context.Context, src value) ([]string, []string, error) {
	names, err := g.tagNames(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	var versions, notes []string
	for _, name := range names {
		v, err := versionOf(g.cfg.Say, value{text: name})
		if err != nil {
			notes = append(notes, fmt.Sprintf("the tag %q is no version tag (v and major.minor.patch) and is left out", clip(g.cfg.Say, []byte(name))))
			continue
		}
		versions = append(versions, v)
	}
	slices.SortFunc(versions, versionCompare)
	return versions, notes, nil
}

// tagNames is the name of every tag of a git source, without refs/tags/.
func (g *Git) tagNames(ctx context.Context, src value) ([]string, error) {
	if src.kind != kindPath {
		return g.remoteTagNames(ctx, src)
	}
	gitDir, err := g.holdSource(ctx, src)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	var tags []gitrun.Tag
	if filepath.Base(gitDir) == ".git" {
		tags, err = r.Tags(ctx, gitDir)
	} else {
		tags, err = r.TagsOf(ctx, gitDir)
	}
	if err != nil {
		return nil, g.answer("git for-each-ref of the source failed", err)
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return names, nil
}

// remoteTagNames lists the tags the host at the URL src advertises, each
// annotated tag's peeled line left out, so each tag is named once. A host
// key ssh does not know is refused with the known_hosts line that fixes it,
// as a fetch's is.
func (g *Git) remoteTagNames(ctx context.Context, src value) ([]string, error) {
	t, err := g.listing(ctx, src)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	refs, err := r.RemoteRefsOf(ctx, src.text, t, gitrun.AllTags())
	if err != nil {
		if strings.HasPrefix(src.text, "ssh://") && hostKeyUnknown(err) {
			host, port := hostOf(src.text)
			return nil, knownHosts(host, port).refused("ssh found that the account's known_hosts holds no key, or another key, for the host " + host + " (port " + cmp.Or(port, "22") + ")")
		}
		if errors.Is(err, gitrun.ErrDeadline) {
			return nil, g.lateListing(err)
		}
		return nil, g.answer("git ls-remote of the source's tags failed", err)
	}
	var names []string
	for _, ref := range refs {
		name, ok := strings.CutPrefix(ref.Name, "refs/tags/")
		if !ok || strings.HasSuffix(name, "^{}") {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

// lateListing is err, a listing that ended at the deadline.
func (g *Git) lateListing(err error) error {
	return g.late(port.ErrListingLate, port.ErrListingLate.Error(), err)
}

// late is err, a run that ended at the deadline, as a *Failed that matches
// mark and says what, over gitrun's own cause.
func (g *Git) late(mark error, what string, err error) error {
	if f, ok := errors.AsType[*gitrun.Failed](err); ok {
		err = f.Err
	}
	out := g.failed(what, err)
	if f, ok := errors.AsType[*Failed](out); ok {
		f.late = mark
	}
	return out
}

// isFolder says whether from is a versions folder: a path, never a URL.
func (g *Git) isFolder(from string, src value) (bool, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return false, nil
	}
	return folderSource(g.cfg.Say, from, src)
}

// versionCompare orders two versions versionOf took, by
// model.ReleaseVersion's order: major, then minor, then patch, each a number.
// Each passed versionOf, so neither parse fails; text order stands in if one
// ever did.
func versionCompare(a, b string) int {
	va, errA := model.ParseReleaseVersion(a)
	vb, errB := model.ParseReleaseVersion(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return va.Compare(vb)
}

// Release places the version of from and answers it with what the source
// says: a git tag's commit and message, nothing for a folder.
func (g *Git) Release(ctx context.Context, from, version string) (model.Placed, error) {
	tag, err := tagOfVersion(g.cfg.Say, version)
	if err != nil {
		return model.Placed{}, err
	}
	return g.placedBy(ctx, from, tag, g.fetch)
}

// Held answers what Release placed, from the releases cache alone.
func (g *Git) Held(ctx context.Context, from, version string) (model.Placed, error) {
	tag, err := tagOfVersion(g.cfg.Say, version)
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
func tagOfVersion(say func(string) string, version string) (string, error) {
	if _, err := versionOf(say, value{text: "v" + version}); err != nil {
		return "", fmt.Errorf("%q is no version, major.minor.patch", clip(say, []byte(version)))
	}
	return "v" + version, nil
}

// Withdrawn reads withdrawn.json of the source: beside the versions of a
// folder, at the tip of a git source's default branch. A folder is read where
// it lies and is never Cached. A source with withdrawn.yaml alone is
// port.ErrOldList, and one whose withdrawn.json is no plain file is
// port.ErrNoPlainList.
func (g *Git) Withdrawn(ctx context.Context, from string) (model.TipFile, error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return model.TipFile{}, err
	}
	folder, err := g.isFolder(from, src)
	if err != nil {
		return model.TipFile{}, err
	}
	if !folder {
		return g.tipFile(ctx, from, WithdrawnFile, oldWithdrawnFile)
	}
	b, err := readWithdrawnFile(src.text)
	if err != nil {
		return model.TipFile{}, err
	}
	return model.TipFile{Bytes: b}, nil
}

// readWithdrawnFile is the plain file withdrawn.json of the folder dir, read
// through a root so that it cannot lead out of dir, at most maxWithdrawn bytes of
// it; one that is no plain file is port.ErrNoPlainList, and one of more bytes is
// an error. Where there is none and withdrawn.yaml is there, a link among them,
// it is port.ErrOldList.
func readWithdrawnFile(dir string) (b []byte, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open the versions folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	b, err = plainWithdrawn(root)
	if !errors.Is(err, fs.ErrNotExist) {
		return b, err
	}
	switch st, old := root.Lstat(oldWithdrawnFile); {
	case errors.Is(old, fs.ErrNotExist) || old == nil && st.IsDir():
		return nil, err
	case old != nil:
		return nil, fmt.Errorf("stat %s of the versions folder: %w", oldWithdrawnFile, old)
	}
	return nil, port.ErrOldList
}

// plainWithdrawn is readWithdrawnFile's read of the one file it reads. What is
// no plain file, itself or behind a link, is not opened, since the open of a
// named pipe waits for a writer. A link that leads out of the folder or to
// nothing is no plain file, and one this account may not follow is an error
// that says so.
func plainWithdrawn(root *os.Root) (b []byte, err error) {
	at, err := root.Lstat(WithdrawnFile)
	if err != nil {
		return nil, fmt.Errorf("stat %s of the versions folder: %w", WithdrawnFile, err)
	}
	link := at.Mode().Type() == fs.ModeSymlink
	if link {
		at, err = root.Stat(WithdrawnFile)
	}
	noPlain := link && err != nil && !errors.Is(err, fs.ErrPermission)
	if noPlain || err == nil && !at.Mode().IsRegular() {
		return nil, port.ErrNoPlainList
	}
	if err != nil {
		return nil, fmt.Errorf("follow %s of the versions folder: %w", WithdrawnFile, err)
	}
	f, err := root.Open(WithdrawnFile)
	if link && errors.Is(err, fs.ErrNotExist) {
		return nil, port.ErrNoPlainList
	}
	if err != nil {
		return nil, fmt.Errorf("open %s of the versions folder: %w", WithdrawnFile, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %s of the versions folder: %w", WithdrawnFile, err)
	}
	if !st.Mode().IsRegular() {
		return nil, port.ErrNoPlainList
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
