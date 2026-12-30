package git

import (
	"bytes"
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

// One file is read at a source's tip without the tip's other files: the
// commit and its folders are fetched with no file contents, the path is found
// by a listing that asks no size, and the one object is fetched by its id.
// That happens in a repository of its own, which git marks as partial and
// which is then kept beside the releases' repository of the source, never as
// it. Whatever stops it, a source that refuses the filter or a fetch by id,
// or a git that reads no partial repository (before 2.44), today's fetch of
// the whole tip answers instead.

// keptTip is the name, beside the releases' repository of the source name, of
// the repository that keeps the tip read this way.
func keptTip(name string) string { return name + ".tip.git" }

// tipFiltered is f, the fetch of a source's HEAD, made without file contents.
func tipFiltered(f verb) verb {
	v := tipOf(f)
	v.v.Args = slices.Insert(slices.Clone(v.v.Args), slices.Index(v.v.Args, gitrun.Word("--end-of-options")),
		gitrun.Word("--filter=blob:none"))
	v.v.Name += "-filtered"
	return v
}

// byID is the fetch f of one object by its id in the place of a tag. It asks
// with nothing said to be there (--refetch): the source leaves out a file of a
// commit the repository says it has.
func byID(f verb) verb {
	v := f
	args := slices.Clone(v.v.Args)
	args[len(args)-1] = gitrun.Slot(gitrun.OID())
	v.v.Args = slices.Insert(args, slices.Index(args, gitrun.Word("--end-of-options")), gitrun.Word("--refetch"))
	v.v.Name = strings.Replace(v.v.Name, "fetch-tag", "fetch-object", 1)
	v.kinds = append(slices.Clone(v.kinds[:len(v.kinds)-1]), gitrun.OID())
	return v
}

// verbCacheNames lists a commit's tree with no size, which a partial
// repository cannot say without the file.
func verbCacheNames() verb {
	return verb{v: gitrun.Verb{Name: "tree-names",
		Args: append(words("ls-tree", "-r", "-z", "--full-tree", "--end-of-options"), gitrun.Slot(gitrun.OID())),
		Max:  maxListing, Objects: true, NoAccount: true, Bare: true}, kinds: []gitrun.Kind{gitrun.OID()}}
}

// parseNames is parseTree of a listing that says no size: each file's is 0.
func parseNames(say func(string) string, out []byte) ([]entry, error) {
	var sized bytes.Buffer
	for rec := range bytes.SplitAfterSeq(out, []byte{0}) {
		head, path, ok := bytes.Cut(rec, []byte{'\t'})
		if !ok {
			sized.Write(rec)
			continue
		}
		size := " 0\t"
		if bytes.HasPrefix(head, []byte("160000 ")) {
			size = " -\t"
		}
		sized.Write(head)
		sized.WriteString(size)
		sized.Write(path)
	}
	return parseTree(say, sized.Bytes())
}

// errTipUnread is keepTipOne's where today's fetch is to answer.
var errTipUnread = errors.New("the tip was not read one file at a time")

// tipOne reads names, a path and tipRead's old, at the tip f's source has
// now, fetching that one file, and keeps the tip it read as r's keptTip. done
// is whether the file and err are the answer. When it is not, the caller
// fetches as it did before, except where late is set: the source sent too
// slowly, and is not asked again.
func (g *Git) tipOne(ctx context.Context, r cacheRepository, w work, f remoteFetch, names [2]string) (_ model.TipFile, done bool, late, err error) {
	// git can keep no partial repository of a path: it names the promisor remote
	// by the source, and refuses a name that starts with /. A path's bytes are
	// this machine's already.
	if f.src.kind == kindPath {
		return model.TipFile{}, false, nil, nil
	}
	var left error
	answer, err := g.keepTipOne(ctx, r, w, f, names, &left)
	switch {
	case errors.Is(err, errTipUnread):
		return model.TipFile{}, false, nil, left
	case errors.Is(err, model.ErrFetchLate):
		return model.TipFile{}, false, err, left
	}
	return answer, true, nil, errors.Join(err, left)
}

// keepTipOne is tipOne's read of a source that is no path. Its error is
// errTipUnread, a fetch that came too late, or what stands at the tip in the
// file's place. left is what kept its own folder from being removed.
func (g *Git) keepTipOne(ctx context.Context, r cacheRepository, w work, f remoteFetch, names [2]string, left *error) (model.TipFile, error) {
	tmp, err := freshFolder(r.cache)
	if err != nil {
		return model.TipFile{}, errTipUnread // today's fetch says why the cache cannot be written
	}
	// after the tip is kept there is no tmp, and removing it is no error
	defer func() { *left = removeTree(r.cache, tmp) }()
	own := filepath.Join(filepath.Dir(r.repo), tmp)
	if err := g.cache(ctx, own, w); err != nil {
		return model.TipFile{}, errTipUnread
	}
	if err := g.fetchFrom(ctx, own, w, remoteFetch{tipFiltered(f.v), f.src, f.vals}); err != nil {
		if errors.Is(err, model.ErrFetchLate) {
			return model.TipFile{}, err
		}
		return model.TipFile{}, errTipUnread // today's fetch answers each refusal
	}
	e, answer, held, ok := g.tipNamed(ctx, own, names)
	if !ok {
		return model.TipFile{}, errTipUnread
	}
	if held == nil {
		data, fetched, err := g.tipBlob(ctx, own, w, f, e.oid)
		switch {
		case !fetched && errors.Is(err, model.ErrFetchLate):
			return model.TipFile{}, err
		case errors.Is(err, gitrun.ErrPastCap) && fetched:
			held = g.failed("the file at the tip is past the cap", fmt.Errorf("%q: %w", clip(g.cfg.Say, []byte(e.path)), err))
		case err != nil:
			return model.TipFile{}, errTipUnread
		default:
			answer.Bytes = data
		}
	}
	// A run killed between these two leaves whatever older tip the releases'
	// repository holds to answer offline, said as cached with its commit.
	if err := g.locked(ctx, r, func() error {
		if err := removeTree(r.cache, keptTip(r.name)); err != nil {
			return err
		}
		return g.rename(r.cache, tmp, keptTip(r.name))
	}); err != nil {
		return model.TipFile{}, errTipUnread
	}
	if held != nil {
		return model.TipFile{}, held
	}
	return answer, nil
}

// tipBlob fetches the object id from f's source into own and reads it.
// fetched says whether err is the read's, not the fetch's.
func (g *Git) tipBlob(ctx context.Context, own string, w work, f remoteFetch, id value) (data []byte, fetched bool, err error) {
	if err := g.fetchFrom(ctx, own, w, remoteFetch{byID(f.v), f.src, append(slices.Clone(f.vals), id)}); err != nil {
		return nil, false, err
	}
	data, err = g.run(ctx, own, verbCacheBlob(), input{}, id)
	if err == nil && data == nil {
		data = []byte{}
	}
	return data, true, err
}

// tipNamed is what the listing of the tip in own says of names: the file's
// entry and an answer with the commit, or held, what stands there in its
// place. ok is false when the tip could not be listed.
func (g *Git) tipNamed(ctx context.Context, own string, names [2]string) (e entry, answer model.TipFile, held error, ok bool) {
	ref, err := parseRev(tipRef)
	if err != nil {
		return entry{}, model.TipFile{}, nil, false
	}
	commit, err := g.cacheResolve(ctx, own, ref)
	if err != nil {
		return entry{}, model.TipFile{}, nil, false
	}
	files, err := g.cacheNames(ctx, own, commit)
	if err != nil {
		return entry{}, model.TipFile{}, nil, false
	}
	e, held = g.tipEntry(files, commit, names[0], names[1])
	return e, model.TipFile{Commit: commit.text}, held, true
}

// cacheNames is cacheTree with no size.
func (g *Git) cacheNames(ctx context.Context, repo string, commit value) ([]entry, error) {
	return g.cacheList(ctx, repo, commit, verbCacheNames(), parseNames)
}

// keptRepo is the repository a kept tip of the source is read in: its keptTip
// where there is one, and else repo, the releases' own. partial says which.
func keptRepo(r cacheRepository) (repo string, partial bool) {
	if _, err := r.cache.Lstat(keptTip(r.name) + "/HEAD"); errors.Is(err, fs.ErrNotExist) || err != nil {
		return r.repo, false
	}
	return filepath.Join(filepath.Dir(r.repo), keptTip(r.name)), true
}

// dropKept takes away the kept tip of one file, once a tip fetched whole is
// newer than it.
func (g *Git) dropKept(ctx context.Context, r cacheRepository) error {
	if _, err := r.cache.Lstat(keptTip(r.name)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return g.locked(ctx, r, func() error {
		if err := removeTree(r.cache, keptTip(r.name)); err != nil {
			return g.failed("the kept tip could not be taken away", err)
		}
		return nil
	})
}
