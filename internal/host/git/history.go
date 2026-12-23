package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The History methods, each one of gitrun's readers. Each checks what the
// caller hands it on its parsed form before anything runs, in this
// adapter's words, and answers in them (answer). A git that is missing is
// a *NotReady naming programs.git and one unsafe to run a *Refused, as
// Who's are; a git too old for the reads, or one before 2.44 in a
// repository with a promisor remote, is a *NotReady; a git that hangs,
// prints past its cap, prints what the verb does not print or fails is a
// *Failed with the run id. A read a shallow clone cannot answer is a
// *NotReady naming git fetch --unshallow. Nothing is fetched: gitrun runs
// every verb that reads objects with no lazy fetch, and a missing object is
// a failure.

// dirOf is root as the folder git runs in: the model's slash form in this
// system's own (filepath.FromSlash), the form gitrun holds to absolute and
// clean.
func dirOf(root model.Root) (string, error) {
	dir := filepath.FromSlash(string(root))
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("the root %q is not absolute", string(root))
	}
	return dir, nil
}

// Base answers the full object name of the one merge base of a and b, each a
// tag, a branch or a commit. None in common, or more than one, is a
// *NoBase. A shallow clone is not ready before merge-base runs, since on a
// cut history it answers a wrong commit.
func (g *Git) Base(ctx context.Context, root model.Root, a, b string) (string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return "", err
	}
	for _, rev := range []string{a, b} {
		if _, err := parseRev(rev); err != nil {
			return "", err
		}
	}
	r, err := g.runner(ctx)
	if err != nil {
		return "", err
	}
	base, err := r.Base(ctx, dir, a, b)
	if err != nil {
		return "", g.answer("git merge-base failed", err)
	}
	return base, nil
}

// Bases answers every merge base of a and b, each a tag, a branch or a
// commit, sorted; none in common is an empty list. Base runs first, so a
// shallow clone is not ready and a rev the repository lacks is a *Missing
// here as there; one base is its answer. With more than one, merge-base
// --all runs again on the two commits a and b name, and each line it prints
// must be a full object name: anything else is failed.
func (g *Git) Bases(ctx context.Context, root model.Root, a, b string) ([]string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	revs := make([]value, 2)
	for i, rev := range []string{a, b} {
		if revs[i], err = parseRev(rev); err != nil {
			return nil, err
		}
	}
	base, err := g.Base(ctx, root, a, b)
	nb, many := errors.AsType[*NoBase](err)
	switch {
	case err == nil:
		return []string{base}, nil
	case !many:
		return nil, err
	case nb.Bases == 0:
		return []string{}, nil
	}
	for i := range revs {
		if revs[i], err = g.resolve(ctx, dir, revs[i]); err != nil {
			return nil, err
		}
	}
	out, err := g.run(ctx, dir, verbBases(), input{}, revs...)
	if err != nil {
		return nil, g.answer("git merge-base failed", err)
	}
	var bases []string
	for line := range strings.Lines(string(out)) {
		c, err := parseOIDLine(g.cfg.Say, []byte(line))
		if err != nil {
			return nil, g.failed("git merge-base printed what it does not print", err)
		}
		bases = append(bases, c.text)
	}
	if len(bases) == 0 {
		return nil, g.failed("git merge-base printed what it does not print", errors.New("no merge base after Base found more than one"))
	}
	slices.Sort(bases)
	return slices.Compact(bases), nil
}

// Files answers the regular files and the links of the tree at rev, or of
// the index when rev is "", sorted by path, a link marked by git's own mode
// field. The index's listing also holds its submodules, each marked so; a
// submodule is not a file, and a tree's listing leaves it out. A rev the
// repository does not have is a *Missing; an index with a merge in progress
// is not ready, and so is a root below the top of its repository.
func (g *Git) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	if rev != "" {
		if _, err := parseRev(rev); err != nil {
			return nil, err
		}
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	list := r.Files
	if rev == "" {
		list = r.Entries // the files and the submodules
	}
	files, err := list(ctx, dir, rev)
	if err != nil {
		return nil, g.answer("git could not list the files", err)
	}
	out := make([]model.Entry, len(files))
	for i, f := range files {
		e, err := entryOf(g.cfg.Say, f)
		if err != nil {
			return nil, g.failed("git listed what is no file of a tree", err)
		}
		out[i] = e.model()
	}
	return out, nil
}

// Blob answers the whole content of the regular file at path as it is at
// rev, or in the index when rev is "". The path is checked before anything
// runs, and never enters git's argv: the file is found in the listing and
// read by its object name. A path the rev lacks, or one that is a link or a
// submodule, matches fs.ErrNotExist; a file past the cap is failed before it
// is read; content of another length than the listing's is failed. It is
// gitrun's Blob, a cat-file of the one object, never a batch.
func (g *Git) Blob(ctx context.Context, root model.Root, rev, path string) ([]byte, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	if err := checkPath(g.cfg.Say, path); err != nil {
		return nil, err
	}
	if rev != "" {
		if _, err := parseRev(rev); err != nil {
			return nil, err
		}
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	out, err := r.Blob(ctx, dir, rev, path)
	answered, err := blobAnswer(g, out, err)
	return answered, g.linked(ctx, root, rev, err)
}

// blobAnswer is gitrun's answer for Blob or Blobs in this adapter's words: a
// path the rev lacks matches fs.ErrNotExist, named as Blob names it.
func blobAnswer[T any](g *Git, out T, err error) (T, error) {
	var none T
	if pe, ok := errors.AsType[*fs.PathError](err); ok && errors.Is(pe, fs.ErrNotExist) {
		return none, &fs.PathError{Op: "blob", Path: pe.Path, Err: fs.ErrNotExist}
	}
	if errors.Is(err, gitrun.ErrPastCap) {
		return none, fmt.Errorf("%w: %w", port.ErrPastCap, g.answer("git cat-file failed", err))
	}
	if err != nil {
		return none, g.answer("git cat-file failed", err)
	}
	return out, nil
}

// linked is err, or, when the path err says rev lacks is a symbolic link of
// rev or lies below one, an error at the link's path that matches
// port.ErrLinked in its place.
// The listing is read only for a path that is lacked.
func (g *Git) linked(ctx context.Context, root model.Root, rev string, err error) error {
	pe, ok := errors.AsType[*fs.PathError](err)
	if !ok || !errors.Is(pe, fs.ErrNotExist) {
		return err
	}
	files, lerr := g.Files(ctx, root, rev)
	if lerr != nil {
		return lerr
	}
	for _, f := range files {
		if f.Link && (f.Path == pe.Path || strings.HasPrefix(pe.Path, f.Path+"/")) {
			return &fs.PathError{Op: "blob", Path: f.Path, Err: port.ErrLinked}
		}
	}
	return err
}

// linkCap is the most a link's text holds: more than a path on any system.
const linkCap = 1 << 16

// LinkTexts answers the text of each link of rev: one listing, and each
// link's object read by its name, one git for each link, which suits a
// handful of them.
func (g *Git) LinkTexts(ctx context.Context, root model.Root, rev string) (map[string]string, error) {
	files, err := g.Files(ctx, root, rev)
	if err != nil {
		return nil, err
	}
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range files {
		if !f.Link {
			continue
		}
		var text bytes.Buffer
		if err := r.BlobTo(ctx, dir, f.Object, &text, linkCap); err != nil {
			return nil, g.answer("git cat-file failed", err)
		}
		out[f.Path] = text.String()
	}
	return out, nil
}

// Blobs answers the content of each of paths at rev, in the order given, as
// Blob answers each one alone: the paths are checked and found in one
// listing, and their objects read by their names, a run for each cap's
// worth of bytes. The first path Blob would refuse is the error, and no
// content is returned with it.
func (g *Git) Blobs(ctx context.Context, root model.Root, rev string, paths []string) ([][]byte, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		if err := checkPath(g.cfg.Say, p); err != nil {
			return nil, err
		}
	}
	if rev != "" {
		if _, err := parseRev(rev); err != nil {
			return nil, err
		}
	}
	if len(paths) == 0 {
		return [][]byte{}, nil
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	out, err := r.Blobs(ctx, dir, rev, paths)
	answered, err := blobAnswer(g, out, err)
	return answered, g.linked(ctx, root, rev, err)
}

// Tags answers every tag, by name, with the commit it names, a tag of a tag
// peeled to its commit. None is an empty list. A tag that names no commit is
// failed, naming it.
func (g *Git) Tags(ctx context.Context, root model.Root) ([]model.Tag, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := r.Tags(ctx, dir)
	if err != nil {
		return nil, g.answer("git for-each-ref failed", err)
	}
	out := make([]model.Tag, len(tags))
	for i, t := range tags {
		out[i] = model.Tag{Name: t.Name, Commit: t.Commit}
	}
	return out, nil
}

// Messages answers the message of each commit of head that base lacks,
// sorted by commit. base and head are checked on their parsed form before
// anything runs: each is a full object name, never a ref name or an option,
// and each must name a commit of the repository by exactly that name, so a
// name of the other hash's length, a short name or a tag's object is
// refused. Each message is read from its commit's object as stored, never
// through git log, which re-codes it from the encoding its author's header
// names and cuts it at a NUL: a commit whose header names another encoding
// than UTF-8, or whose message holds a NUL, is gitrun's ErrHidden naming it.
// A range past a verb's cap is failed, never cut.
func (g *Git) Messages(ctx context.Context, root model.Root, base, head string) ([]model.Message, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	for _, s := range []string{base, head} {
		if _, err := fullName(g.cfg.Say, s); err != nil {
			return nil, err
		}
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	msgs, err := r.Messages(ctx, dir, base, head)
	if errors.Is(err, gitrun.ErrHidden) {
		return nil, fmt.Errorf("git messages: %w", err)
	}
	if err != nil {
		return nil, g.answer("git could not read the messages", err)
	}
	out := make([]model.Message, len(msgs))
	for i, m := range msgs {
		out[i] = model.Message{Commit: m.Commit, Text: m.Text}
	}
	return out, nil
}

// fullName checks an end of a range on its parsed form: a full object name
// and nothing else, so a ref name, a short name or an option is refused
// before anything runs.
func fullName(say func(string) string, s string) (value, error) {
	v, err := parseOID(say, s)
	if err != nil {
		return value{}, fmt.Errorf("%w: an end of a range is a full object name: %w", errBadRev, err)
	}
	return v, nil
}

// Commits answers the commits reachable from to and not from from, each
// with its parents, every commit after its parents; none is an empty list.
// A shallow clone is not ready: its first commits name no parent they have.
func (g *Git) Commits(ctx context.Context, root model.Root, from, to string) ([]model.Commit, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	for _, rev := range []string{from, to} {
		if _, err := parseRev(rev); err != nil {
			return nil, err
		}
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	commits, err := r.Commits(ctx, dir, from, to)
	if err != nil {
		return nil, g.answer("git rev-list failed", err)
	}
	out := make([]model.Commit, len(commits))
	for i, c := range commits {
		out[i] = model.Commit{ID: c.ID, Parents: slices.Clone(c.Parents)}
	}
	return out, nil
}

// Merging answers the commits the merge in progress in root's worktree
// brings in, from the MERGE_HEAD file git writes when a merge stops before
// its commit, and none when there is no such file. The file is read
// itself, never a rev named MERGE_HEAD: with no file, rev-parse falls
// through to a tag or a branch of that name, and that is no merge. Each
// line names a commit the repository holds, or the answer is failed.
func (g *Git) Merging(ctx context.Context, root model.Root) ([]string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	heads, err := r.Merging(ctx, dir)
	if err != nil {
		return nil, g.answer("the merge in progress could not be read", err)
	}
	return heads, nil
}

// WorkObjects answers the object name git would give each of paths, a file
// of the work tree at root, if its bytes were staged as they are, in the
// order given, with no attribute read and nothing written: a file git
// would filter answers the name of its bytes, not of what git add would
// store, and so differs from its base. A path that is no regular file
// reached through no link from root answers "". The paths are relative to
// root, as Files names them; root is the top of the repository, which Files
// checks. No path is an empty list, and nothing runs.
func (g *Git) WorkObjects(ctx context.Context, root model.Root, paths []string) ([]string, error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return []string{}, nil
	}
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := r.WorkObjects(ctx, dir, paths)
	if err != nil {
		return nil, g.answer("git hash-object failed", err)
	}
	return ids, nil
}

// regular is files without its links and submodules: what Fetch writes is
// regular files alone, as before links were listed.
func regular(files []entry) []entry {
	return slices.DeleteFunc(files, func(e entry) bool { return e.link || e.gitlink })
}

// tree is the regular files, links and submodules of the commit rev names
// in dir, the top of its work tree, each held to this adapter's rules
// again.
func (g *Git) tree(ctx context.Context, dir string, rev value) ([]entry, error) {
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	listed, err := r.Entries(ctx, dir, rev.text)
	if err != nil {
		return nil, g.answer("git ls-tree failed", err)
	}
	files := make([]entry, len(listed))
	for i, e := range listed {
		if files[i], err = entryOf(g.cfg.Say, e); err != nil {
			return nil, g.failed("git ls-tree printed what it does not print", err)
		}
	}
	return files, nil
}

// resolve is the full object name of the commit rev names in dir. A rev
// that names none is a *Missing, or not ready in a shallow clone, where it
// may be past the cut.
func (g *Git) resolve(ctx context.Context, dir string, rev value) (value, error) {
	r, err := g.runner(ctx)
	if err != nil {
		return value{}, err
	}
	id, err := r.Resolve(ctx, dir, rev.text)
	if err != nil {
		return value{}, g.answer("git rev-parse failed", err)
	}
	c, err := parseOID(g.cfg.Say, id)
	if err != nil {
		return value{}, g.failed("git rev-parse printed what it does not print", err)
	}
	return c, nil
}

// ready is nil when a verb that reads objects may run in dir, the top of a
// work tree: gitrun's Ready, which reads the git's version once for its
// file (history-version-bands).
func (g *Git) ready(ctx context.Context, dir string) error {
	r, err := g.runner(ctx)
	if err != nil {
		return err
	}
	if err := r.Ready(ctx, dir); err != nil {
		return g.answer("git version could not be read", err)
	}
	return nil
}
