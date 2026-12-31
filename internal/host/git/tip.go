package git

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tipRef is the ref of a source's cache repository that holds the tip of
// the source's default branch, as the last TipFile that reached the source
// fetched it. It is outside refs/tags, so no tag Fetch fetches is ever it,
// and outside refs/heads.
const tipRef = "refs/gragas/tip"

// tipOf is the fetch verb v, one transport's fetch of a tag, made to fetch
// the source's HEAD to tipRef in its place: its last slot, the tag's
// refspec, becomes the fixed refspec +HEAD:refs/gragas/tip, which moves
// tipRef to whatever HEAD names now, the default branch's tip a host
// advertises, and fetches no tag (the fetch's --no-tags). Every other word,
// pair and pin of v stays as it is.
func tipOf(v verb) verb {
	args := slices.Clone(v.v.Args)
	args[len(args)-1] = gitrun.Word("+HEAD:" + tipRef)
	v.v.Args = args
	v.v.Name = strings.Replace(v.v.Name, "fetch-tag", "fetch-tip", 1)
	v.kinds = slices.Clone(v.kinds[:len(v.kinds)-1])
	return v
}

// TipFile reads the file at path at the tip of from's default branch. from
// is judged and reached as Fetch judges and reaches it (parseSource,
// transport), and path is checked on its parsed form (checkPath) before
// anything runs. The tip is fetched by its own refspec, HEAD and nothing
// else, to tipRef (tipOf), never to a tag: first with no file contents, into
// a repository of its own beside the source's in the releases cache (tipOne),
// and where that does not serve, whole into the source's bare repository. The
// file is read there: the commit's
// listing is searched for path itself, byte for byte, so no pattern or
// revision syntax in it is ever read, and the one blob it names is printed.
// Nothing is checked out and no work tree is made. A path the listing does
// not hold as a regular file, a link or a submodule among them, matches
// fs.ErrNotExist.
//
// When the source cannot be reached (unreached), the file is read at the
// tipRef the cache kept, marked Cached; a cache that kept none is the
// fetch's error joined with port.ErrNotFetched. A refusal of from, its
// transport or its host key is answered as it is.
//
// The tip is what the source's HEAD names as the source advertises it: a
// host's default branch. A source whose own HEAD is detached, or whose
// owner points it elsewhere, is read there; that owner could change the
// file itself as well.
func (g *Git) TipFile(ctx context.Context, from, path string) (model.TipFile, error) {
	return g.tipFile(ctx, from, path, "")
}

// tipFile is TipFile where old is "". Else path is a list that is read and old
// a name of it that is not: port.ErrNoPlainList where the tip holds a link, a
// submodule or a folder at path, and port.ErrOldList where it holds nothing
// there and something at old.
func (g *Git) tipFile(ctx context.Context, from, path, old string) (_ model.TipFile, err error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return model.TipFile{}, err
	}
	if err := checkPath(g.cfg.Say, path); err != nil {
		return model.TipFile{}, err
	}
	fetch, vals, reach := g.transport(ctx, src)
	if reach != nil && !unreached(src, reach) {
		return model.TipFile{}, reach
	}
	if g.cfg.Releases == "" {
		return model.TipFile{}, errors.New("the adapter was made with no releases cache, so nothing can be fetched")
	}
	rels, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return model.TipFile{}, fmt.Errorf("the releases cache: %w", err)
	}
	sum := digest.Sum([]byte(src.text))
	name := hex.EncodeToString(sum[:16])
	repo := filepath.Join(rels.text, name+".git")
	cache, err := g.openCache(rels.text)
	if err != nil {
		return model.TipFile{}, err
	}
	defer func() { err = errors.Join(err, cache.Close()) }()
	if err := private(cache, name+".git"); err != nil {
		return model.TipFile{}, g.failed("the releases cache could not be made", err)
	}
	w, err := newWork(nil, rels.text)
	if err != nil {
		return model.TipFile{}, g.failed("the releases cache could not be written", err)
	}
	defer g.done(w, &err)
	r := cacheRepository{cache, name, repo}
	if err := g.locked(ctx, r, func() error { return g.cache(ctx, repo, w) }); err != nil {
		return model.TipFile{}, err
	}
	if reach == nil {
		return g.tipReached(ctx, r, w, remoteFetch{fetch, src, vals}, [2]string{path, old}, from)
	}
	return g.tipKept(ctx, r, [2]string{path, old}, from, reach)
}

// tipReached is tipFile of a source that can be asked: one file of its tip
// (tipOne), or else the whole tip, fetched into r.
func (g *Git) tipReached(ctx context.Context, r cacheRepository, w work, f remoteFetch, names [2]string, from string) (model.TipFile, error) {
	read, done, reach, err := g.tipOne(ctx, r, w, f, names)
	if done || err != nil {
		return read, err
	}
	if reach == nil {
		reach = g.received(ctx, r, w, remoteFetch{tipOf(f.v), f.src, f.vals}, landTip())
	}
	switch {
	case reach == nil:
		if err := g.dropKept(ctx, r); err != nil {
			return model.TipFile{}, err
		}
		return g.tipAnswer(ctx, r.repo, false, names, from, nil)
	case !unreached(f.src, reach):
		return model.TipFile{}, reach
	}
	return g.tipKept(ctx, r, names, from, reach)
}

// tipKept answers from the tip the cache kept, after reach.
func (g *Git) tipKept(ctx context.Context, r cacheRepository, names [2]string, from string, reach error) (model.TipFile, error) {
	kept, partial := keptRepo(r)
	return g.tipAnswer(ctx, kept, partial, names, from, reach)
}

// tipAnswer reads the first of names, the second being tipRead's old, at
// the tip repo holds, and answers it: live when
// reach, what reaching from answered, is nil, else as the kept tip's, marked
// Cached. A kept tip with no file at path is its commit, Cached, beside the
// fs.ErrNotExist, so a blocked fetch is never taken for a live one; a cache
// that kept no tip is port.ErrNotFetched.
func (g *Git) tipAnswer(ctx context.Context, repo string, partial bool, names [2]string, from string, reach error) (model.TipFile, error) {
	f, err := g.tipRead(ctx, repo, partial, names[0], names[1])
	if reach == nil {
		if err != nil {
			return model.TipFile{}, err
		}
		return f, nil
	}
	if m, ok := errors.AsType[*Missing](err); ok && m != nil {
		return model.TipFile{}, errors.Join(reach,
			fmt.Errorf("%w: %s %s, and the cache kept no tip of it", port.ErrNotFetched, clip(g.cfg.Say, []byte(from)), reachWords(reach)))
	}
	if err != nil && errors.Is(err, fs.ErrNotExist) && f.Commit != "" {
		kept := model.TipFile{Commit: f.Commit, Cached: true}
		if reach != nil {
			kept.Unread = reachWords(reach)
		}
		return kept, errors.Join(reach, err)
	}
	if err != nil {
		return model.TipFile{}, errors.Join(reach, err)
	}
	f.Cached = true
	if reach != nil {
		f.Unread = reachWords(reach)
	}
	return f, nil
}

// reachWords says why reach left the source's tip unread, in the words that
// follow "the source".
func reachWords(reach error) string {
	if errors.Is(reach, errNoSmartProtocol) {
		return noSmartProtocol
	}
	if n, ok := errors.AsType[*notLanded](reach); ok && n != nil {
		return "was read, but the cache could not take in what it sent"
	}
	if _, ok := errors.AsType[*notAsked](reach); ok {
		if not, ok := errors.AsType[*NotReady](reach); ok {
			return "was not asked: " + not.Observed() + "; to mend it: " + strings.Join(not.Steps(), "; ")
		}
	}
	return "could not be reached"
}

// unreached is whether err, what reaching src answered, says src could not
// be reached rather than that something was refused: git's fetch, or a
// read on the way to src, failed (*Failed), src was never asked, for the temp
// folder is refused (*notAsked), or src is a path where nothing is now. Any
// other refusal (*Refused, *NotReady, a host key ssh does not know) is never
// unreached.
func unreached(src value, err error) bool {
	if f, ok := errors.AsType[*Failed](err); ok && f != nil {
		return true
	}
	if _, ok := errors.AsType[*notAsked](err); ok {
		return true
	}
	if src.kind != kindPath {
		return false
	}
	_, lerr := os.Lstat(src.text)
	return errors.Is(lerr, fs.ErrNotExist)
}

// tipRead reads the file at path, checked, at the commit tipRef names in
// repo, a bare repository of the cache: the commit's listing is searched
// for path itself, and the blob of a regular file there is printed, held
// to the listing's size and to the cap. What stands at path instead, or at old,
// is answered as tipFile says: one listing answers both names, so no fetch
// comes between. A cache with no tipRef is a *Missing.
func (g *Git) tipRead(ctx context.Context, repo string, partial bool, path, old string) (model.TipFile, error) {
	ref, err := parseRev(tipRef)
	if err != nil {
		return model.TipFile{}, err
	}
	commit, err := g.cacheResolve(ctx, repo, ref)
	if err != nil {
		return model.TipFile{}, err
	}
	list := g.cacheTree
	if partial {
		list = g.cacheNames
	}
	files, err := list(ctx, repo, commit)
	if err != nil {
		return model.TipFile{}, err
	}
	e, held := g.tipEntry(files, commit, path, old)
	if held != nil {
		// the commit is named beside the error, so a read at a kept tip can
		// say which tip held no file
		if errors.Is(held, fs.ErrNotExist) {
			return model.TipFile{Commit: commit.text}, held
		}
		return model.TipFile{}, held
	}
	if e.size > maxListing {
		return model.TipFile{}, g.failed("the file at the tip is past the cap", fmt.Errorf("%w: %q is %d bytes", gitrun.ErrPastCap, e.path, e.size))
	}
	data, err := g.run(ctx, repo, verbCacheBlob(), input{}, e.oid)
	switch {
	case err != nil && partial && ctx.Err() == nil && !errors.Is(err, gitrun.ErrPastCap):
		// the kept tip holds its listing and only the files it was asked for
		return model.TipFile{}, fmt.Errorf("%w: the cache kept the tip without %q", port.ErrNotFetched, clip(g.cfg.Say, []byte(e.path)))
	case err != nil:
		return model.TipFile{}, g.answer("git cat-file of the file at the tip failed", err)
	}
	if !partial && int64(len(data)) != e.size {
		return model.TipFile{}, g.failed("git cat-file printed what it does not print", fmt.Errorf("%q is %d bytes, and the listing says %d", e.path, len(data), e.size))
	}
	if data == nil {
		data = []byte{} // an empty file is an empty slice, as Blob answers one
	}
	return model.TipFile{Bytes: data, Commit: commit.text}, nil
}

// tipEntry is the regular file at path in files, the listing of commit. What
// stands at path instead, or at old, is answered as tipFile says.
func (g *Git) tipEntry(files []entry, commit value, path, old string) (entry, error) {
	at := func(p string) (int, bool) {
		return slices.BinarySearchFunc(files, p, func(e entry, p string) int { return strings.Compare(e.path, p) })
	}
	i, found := at(path)
	if !found || files[i].link || files[i].gitlink {
		if old != "" {
			if below, _ := at(path + "/"); found || below < len(files) && strings.HasPrefix(files[below].path, path+"/") {
				return entry{}, port.ErrNoPlainList
			}
			if _, there := at(old); there {
				return entry{}, port.ErrOldList
			}
		}
		return entry{}, fmt.Errorf("%q is no file at the tip %s: %w", clip(g.cfg.Say, []byte(path)), commit.text, fs.ErrNotExist)
	}
	return files[i], nil
}
