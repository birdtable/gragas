package porttest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Rev is one revision of a seeded repository: the commit it names and the
// files of its tree.
type Rev struct {
	Commit string
	Files  map[string]string
	// Links are the symbolic links of the tree, by path, each with the
	// path it names: Files lists them with Link set, and Blob never reads
	// one.
	Links map[string]string
}

// Repo is one seeded repository's history. A test seeds exactly the trees it
// reads; the fake never derives one.
type Repo struct {
	// Tags are the tags, by name.
	Tags map[string]Rev
	// Heads are the branches, by name: a rev as a tag is, and never a tag.
	Heads map[string]Rev
	// Index is the files of the index, the rev "", and IndexLinks its
	// symbolic links, as a Rev's Links are.
	Index, IndexLinks map[string]string
	// IndexSubmodules are the index's submodules, by path, each with the full
	// object name of the commit it names.
	IndexSubmodules map[string]string
	// Who is the configured identity; nil is none configured.
	Who *model.Identity
	// Bases are the merge bases the test seeded, by the pair of revs in
	// either order, as the full object name; "" is histories with no commit
	// in common.
	Bases map[[2]string]string
	// Many are the merge bases of each pair of revs that has more than one,
	// as after a criss-cross merge, by the pair in either order, each a full
	// object name: Base answers an error matching ErrNoBase for such a pair,
	// and Bases the list, sorted. A pair here is never read from Bases.
	Many map[[2]string][]string
	// Revs are the commits that are neither a tag nor a branch, such as the
	// commits a branch holds below its head, found by Commit.
	Revs []Rev
	// Parents are each commit's parents, in its order, by commit; Commits
	// walks them, and a commit it meets that is not here is unseeded.
	Parents map[string][]string
	// Head is what HeadTree answers; nil is a repository no test seeded it
	// for, and the call fails.
	Head *model.HeadTree
	// Hooks is what HooksHere answers, its files cut to the names asked; nil is
	// a clone set up to start the project's own hooks (armedHooks).
	Hooks *model.HooksHere
	// Merging are the commits a merge in progress brings in; nil is none.
	Merging []string
	// Logs are the messages of each range the test seeded, by its base and
	// head, each a full object name, in that order, each as its object
	// stores it.
	Logs map[[2]string][]model.Message
	// Encodings are the encodings the commits' headers name, by full object
	// name; a commit not here names none.
	Encodings map[string]string
}

// SeedRepo makes root a repository with the history r.
func (w *World) SeedRepo(root model.Root, r Repo) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.repos[root] = r
}

type historyPort struct{ w *World }

// armedHooks is the hooks folder of a clone set up as husky sets one: a file of
// each name, with the bytes of the tree's own hook of that name where it has
// one. The caller holds w.mu.
func (w *World) armedHooks(root model.Root, names []string) model.HooksHere {
	out := model.HooksHere{Below: ".husky/_", Files: map[string]model.HookThere{}}
	for _, name := range names {
		var there model.HookThere
		if t := w.roots[root]; t != nil {
			for _, folder := range []string{".husky", ".githooks", "hooks"} {
				if data, ok := t.files[folder+"/"+name]; ok {
					there.Bytes = []byte(data)
					break
				}
			}
		}
		out.Files[name] = there
	}
	return out
}

// repoOf is the seeded repository of root, or fails the test for call.
func (w *World) repoOf(call string, root model.Root) (Repo, error) {
	if r, ok := w.repos[root]; ok {
		return r, nil
	}
	return Repo{}, w.unseeded(call, "the root %q holds no seeded history; call SeedRepo", root)
}

// revFiles is the files at rev: a tag or branch name, a commit, or "" for
// the index.
func (r Repo) revFiles(rev string) (map[string]string, bool) {
	at, ok := r.rev(rev)
	return at.Files, ok
}

// lacked is the error of a read of p, which rev holds as no file: ErrLinked
// at the link's path when rev has a link at p or above it.
func (r Repo) lacked(rev, p string) error {
	at, _ := r.rev(rev)
	for q := p; q != "." && q != "/"; q = path.Dir(q) {
		if _, ok := at.Links[q]; ok {
			return &fs.PathError{Op: "blob", Path: q, Err: port.ErrLinked}
		}
	}
	return notExist("blob", p)
}

// rev is the tree at rev: a tag or branch name, a commit, or "" for the
// index.
func (r Repo) rev(rev string) (Rev, bool) {
	if rev == "" {
		return Rev{Files: r.Index, Links: r.IndexLinks}, true
	}
	if t, ok := r.Tags[rev]; ok {
		return t, true
	}
	if h, ok := r.Heads[rev]; ok {
		return h, true
	}
	for _, revs := range []map[string]Rev{r.Tags, r.Heads} {
		for _, t := range revs {
			if t.Commit == rev {
				return t, true
			}
		}
	}
	for _, t := range r.Revs {
		if t.Commit == rev {
			return t, true
		}
	}
	return Rev{}, false
}

// commitOf is the commit rev names: a tag's or a branch's, or rev itself
// where a seeded commit is it.
func (r Repo) commitOf(rev string) (string, bool) {
	if t, ok := r.Tags[rev]; ok {
		return t.Commit, true
	}
	if h, ok := r.Heads[rev]; ok {
		return h.Commit, true
	}
	if _, ok := r.Parents[rev]; ok {
		return rev, true
	}
	return "", false
}

func (x historyPort) Merging(_ context.Context, root model.Root) ([]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Merging", root)
	if err != nil {
		return nil, err
	}
	return append([]string{}, r.Merging...), nil
}

// Commits walks the seeded parents from to, leaving out every commit from
// reaches, and answers each commit after its parents, a commit's parents in
// their order before it.
func (x historyPort) Commits(_ context.Context, root model.Root, from, to string) ([]model.Commit, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Commits", root)
	if err != nil {
		return nil, err
	}
	ends := [2]string{}
	for i, rev := range []string{from, to} {
		c, ok := r.commitOf(rev)
		if !ok {
			return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
		}
		ends[i] = c
	}
	reached := map[string]bool{}
	if c, ok := r.walk(ends[0], reached, func(model.Commit) {}); !ok {
		return nil, x.w.unseeded("History.Commits", "no parents of %q were seeded", c)
	}
	out := []model.Commit{}
	if c, ok := r.walk(ends[1], reached, func(m model.Commit) { out = append(out, m) }); !ok {
		return nil, x.w.unseeded("History.Commits", "no parents of %q were seeded", c)
	}
	return out, nil
}

// walk visits c and every seeded parent it reaches that reached does not hold
// yet, marking each, and hands each to emit after its parents, in their
// order. It answers false and the commit whose parents were not seeded.
func (r Repo) walk(c string, reached map[string]bool, emit func(model.Commit)) (string, bool) {
	if reached[c] {
		return "", true
	}
	parents, ok := r.Parents[c]
	if !ok {
		return c, false
	}
	reached[c] = true
	for _, p := range parents {
		if bad, ok := r.walk(p, reached, emit); !ok {
			return bad, false
		}
	}
	emit(model.Commit{ID: c, Parents: slices.Clone(parents)})
	return "", true
}

func (x historyPort) Base(_ context.Context, root model.Root, a, b string) (string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Base", root)
	if err != nil {
		return "", err
	}
	if many, ok := r.many(a, b); ok {
		return "", fmt.Errorf("%q and %q have %d merge bases, and none is picked: %w", a, b, len(many), port.ErrNoBase)
	}
	for k, v := range r.Bases {
		if k == [2]string{a, b} || k == [2]string{b, a} {
			if v == "" {
				return "", fmt.Errorf("%q and %q have no commit in common: %w", a, b, port.ErrNoBase)
			}
			return v, nil
		}
	}
	return "", x.w.unseeded("History.Base", "no merge base of %q and %q was seeded", a, b)
}

// many is the seeded merge bases of a and b, in either order, when the pair
// has more than one.
func (r Repo) many(a, b string) ([]string, bool) {
	for k, v := range r.Many {
		if k == [2]string{a, b} || k == [2]string{b, a} {
			return v, true
		}
	}
	return nil, false
}

func (x historyPort) Bases(_ context.Context, root model.Root, a, b string) ([]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Bases", root)
	if err != nil {
		return nil, err
	}
	if many, ok := r.many(a, b); ok {
		out := slices.Clone(many)
		slices.Sort(out)
		return out, nil
	}
	for k, v := range r.Bases {
		if k == [2]string{a, b} || k == [2]string{b, a} {
			if v == "" {
				return []string{}, nil
			}
			return []string{v}, nil
		}
	}
	for _, rev := range []string{a, b} {
		if _, ok := r.rev(rev); !ok && r.Parents[rev] == nil {
			return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
		}
	}
	return nil, x.w.unseeded("History.Bases", "no merge base of %q and %q was seeded", a, b)
}

func (x historyPort) Files(_ context.Context, root model.Root, rev string) ([]model.Entry, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Files", root)
	if err != nil {
		return nil, err
	}
	at, ok := r.rev(rev)
	if !ok {
		return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
	}
	out := make([]model.Entry, 0, len(at.Files)+len(at.Links))
	for p, c := range at.Files {
		out = append(out, model.Entry{Path: p, Size: int64(len(c)), Object: objectOf(c)})
	}
	for p, to := range at.Links {
		out = append(out, model.Entry{Path: p, Size: int64(len(to)), Link: true, Object: objectOf(to)})
	}
	if rev == "" {
		for p, commit := range r.IndexSubmodules {
			out = append(out, model.Entry{Path: p, Submodule: true, Object: commit})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// WorkObjects answers the Object of each of paths as the world's tree at
// root holds it now, the tree Seed made and the Writer changed: "" for a
// path that is not a file of it, one at or below a link, one that is not a
// path a root may name, and one that begins with a double quote, as the
// adapter answers them. A root never seeded is unseeded.
func (x historyPort) WorkObjects(_ context.Context, root model.Root, paths []string) ([]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("History.WorkObjects", root)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		if p == "" || inside(p) != nil || strings.HasPrefix(p, `"`) || t.linked("work", p) != nil {
			continue
		}
		if c, ok := t.files[p]; ok {
			out[i] = objectOf(c)
		}
	}
	return out, nil
}

// objectOf is the fake's Object of content: the same for the same bytes and
// another for others, and never git's own name, so no test leans on how git
// makes one.
func objectOf(content string) string {
	return digestOf("blob", content)
}

func (x historyPort) Blob(_ context.Context, root model.Root, rev, p string) ([]byte, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Blob", root)
	if err != nil {
		return nil, err
	}
	files, ok := r.revFiles(rev)
	if !ok {
		return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
	}
	if c, ok := files[p]; ok {
		return blobOf(p, c)
	}
	return nil, r.lacked(rev, p)
}

// maxBlob is the most one blob read hands back, as the git adapter's is.
const maxBlob = 4 << 20

// blobOf is the content c of p as a blob read answers it.
func blobOf(p, c string) ([]byte, error) {
	if len(c) > maxBlob {
		return nil, fmt.Errorf("%q: %w", p, port.ErrPastCap)
	}
	return []byte(c), nil
}

func (x historyPort) Blobs(_ context.Context, root model.Root, rev string, paths []string) ([][]byte, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Blobs", root)
	if err != nil {
		return nil, err
	}
	files, ok := r.revFiles(rev)
	if !ok {
		return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
	}
	out := make([][]byte, 0, len(paths))
	for _, p := range paths {
		c, ok := files[p]
		if !ok {
			return nil, r.lacked(rev, p)
		}
		b, err := blobOf(p, c)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (x historyPort) LinkTexts(_ context.Context, root model.Root, rev string) (map[string]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.LinkTexts", root)
	if err != nil {
		return nil, err
	}
	at, ok := r.rev(rev)
	if !ok {
		return nil, fmt.Errorf("the revision %q does not exist: %w", rev, port.ErrNoRev)
	}
	out := map[string]string{}
	maps.Copy(out, at.Links)
	return out, nil
}

func (x historyPort) HeadTree(_ context.Context, root model.Root) (model.HeadTree, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.HeadTree", root)
	if err != nil {
		return model.HeadTree{}, err
	}
	if r.Head == nil {
		return model.HeadTree{}, x.w.unseeded("History.HeadTree", "the root %q holds no seeded HEAD; set Repo.Head", root)
	}
	out := *r.Head
	out.Untracked = append([]string{}, r.Head.Untracked...)
	return out, nil
}

func (x historyPort) HooksHere(_ context.Context, root model.Root, names []string) (model.HooksHere, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.HooksHere", root)
	if err != nil {
		return model.HooksHere{}, err
	}
	if r.Hooks == nil {
		return x.w.armedHooks(root, names), nil
	}
	out := *r.Hooks
	out.Files = map[string]model.HookThere{}
	for _, name := range names {
		if there, ok := r.Hooks.Files[name]; ok {
			out.Files[name] = there
		}
	}
	return out, nil
}

func (x historyPort) Tags(_ context.Context, root model.Root) ([]model.Tag, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Tags", root)
	if err != nil {
		return nil, err
	}
	out := make([]model.Tag, 0, len(r.Tags))
	for n, t := range r.Tags {
		out = append(out, model.Tag{Name: n, Commit: t.Commit})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Messages answers the seeded messages of base..head, sorted by commit. A
// base or head that is not a full object name, or names no commit the
// repository was seeded with, is refused, as the adapter refuses it; so is
// a range with a message holding a NUL, or under a header that names an
// encoding other than UTF-8, naming the commit.
func (x historyPort) Messages(_ context.Context, root model.Root, base, head string) ([]model.Message, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Messages", root)
	if err != nil {
		return nil, err
	}
	for _, end := range []string{base, head} {
		if !r.isCommit(end) {
			return nil, fmt.Errorf("an end of a range is the full object name of a commit of the repository: %q is not", end)
		}
	}
	msgs, ok := r.Logs[[2]string{base, head}]
	if !ok {
		return nil, x.w.unseeded("History.Messages", "no messages of %s..%s were seeded", base, head)
	}
	for _, m := range msgs {
		if enc := r.Encodings[m.Commit]; enc != "" && !strings.EqualFold(enc, "utf-8") && !strings.EqualFold(enc, "utf8") {
			return nil, fmt.Errorf("a commit's message cannot be read whole: the commit %s: its header names the encoding %q", m.Commit, enc)
		}
		if strings.ContainsRune(m.Text, 0) {
			return nil, fmt.Errorf("a commit's message cannot be read whole: the commit %s: its message holds a NUL", m.Commit)
		}
	}
	out := slices.Clone(msgs)
	slices.SortFunc(out, func(a, b model.Message) int { return strings.Compare(a.Commit, b.Commit) })
	if out == nil {
		out = []model.Message{}
	}
	return out, nil
}

// isCommit is whether name is the full object name of a commit the
// repository was seeded with: a tag's or a branch's, or an end of a seeded
// range.
func (r Repo) isCommit(name string) bool {
	if len(name) != 40 && len(name) != 64 || strings.Trim(name, "0123456789abcdef") != "" {
		return false
	}
	for _, revs := range []map[string]Rev{r.Tags, r.Heads} {
		for _, t := range revs {
			if t.Commit == name {
				return true
			}
		}
	}
	for k := range r.Logs {
		if k[0] == name || k[1] == name {
			return true
		}
	}
	return false
}

func (x historyPort) Who(_ context.Context, root model.Root) (model.Identity, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Who", root)
	if err != nil {
		return model.Identity{}, err
	}
	if r.Who == nil {
		return model.Identity{}, errors.New("the repository has no identity configured")
	}
	return *r.Who, nil
}

// TagMade is one folder the Remote tagged: the repository, the folder, what
// TagFolder answered and the message of its commit and tag.
type TagMade struct {
	Root    model.Root
	Folder  string
	Made    model.FolderTag
	Message string
}

// SeedRelease makes the tag of the source from fetchable, holding files.
func (w *World) SeedRelease(from, tag string, files map[string]string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.releases[from] == nil {
		w.releases[from] = map[string]map[string]string{}
	}
	w.releases[from][tag] = maps.Clone(files)
}

// SeedTag makes the tag of the source from an annotated tag at commit, a full
// object name of 40 lowercase hex digits, holding message, so Medium.Release
// answers them. The tag's files are SeedRelease's; a tag SeedTag never made
// is lightweight, at a commit the fake names from the files it holds.
func (w *World) SeedTag(from, tag, commit, message string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.tagInfos == nil {
		w.tagInfos = map[string]map[string]model.TagInfo{}
	}
	if w.tagInfos[from] == nil {
		w.tagInfos[from] = map[string]model.TagInfo{}
	}
	w.tagInfos[from][tag] = model.TagInfo{Commit: commit, Message: message, Annotated: true}
}

// SeedAnnotatedRelease makes the tag of the source from fetchable, holding
// files, as an annotated tag whose message is a release's:
// "release <name> <version>", a blank line and the fingerprint of files, as
// TreeSum gives it. It answers the fingerprint, so a test can name it. The
// commit is named by the source and the tag.
func (w *World) SeedAnnotatedRelease(from, tag, name string, files map[string]string) string {
	sum := TreeSum(files)
	w.SeedRelease(from, tag, files)
	w.SeedTag(from, tag, digestOf("commit", from, tag)[:40], TagMessage(name, strings.TrimPrefix(tag, "v"), sum))
	return sum
}

// SeedFolderRelease makes the version of the versions folder from fetchable,
// holding files, as a folder source is: its Medium.Release names no commit
// and no message, and says Folder. Nothing states its fingerprint.
func (w *World) SeedFolderRelease(from, tag string, files map[string]string) {
	w.SeedRelease(from, tag, files)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.tagInfos == nil {
		w.tagInfos = map[string]map[string]model.TagInfo{}
	}
	if w.tagInfos[from] == nil {
		w.tagInfos[from] = map[string]model.TagInfo{}
	}
	w.tagInfos[from][tag] = model.TagInfo{Folder: true}
}

// TagMessage is the message of a release's annotated tag: the first line
// "release <name> <version>" and the line "fingerprint: <fingerprint>".
func TagMessage(name, version, fingerprint string) string {
	return "release " + name + " " + version + "\n\nfingerprint: " + fingerprint + "\n"
}

// digestOf is a short stable name for parts, so nothing the fake makes is a
// constant.
func digestOf(parts ...string) string {
	h := digest.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return digest.HexOf(h)
}

// RemoteMissing makes every Remote method answer ErrUnavailable, as the
// Remote of a run whose settings name no git does.
func (w *World) RemoteMissing() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.unready = true
}

// unreadyRemote is the error of a Remote method under RemoteMissing, or nil.
// The caller holds w.mu.
func (w *World) unreadyRemote(call string) error {
	if !w.unready {
		return nil
	}
	return fmt.Errorf("%s: %w: %w", call, model.NoGit{SettingsFile: w.noGitAt}, port.ErrUnavailable)
}

// NoGitAt is RemoteMissing for a run whose settings file is at file.
func (w *World) NoGitAt(file string) {
	w.RemoteMissing()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.noGitAt = file
}

type remotePort struct{ w *World }

func (x remotePort) fetch(_ context.Context, from, tag string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.Fetch"); err != nil {
		return "", err
	}
	if from == "" || tag == "" {
		return "", errors.New("a fetch names a source and a tag")
	}
	tags, ok := x.w.releases[from]
	if !ok {
		return "", x.w.unseeded("Remote.Fetch", "the source %q has no seeded release; call SeedRelease", from)
	}
	files, ok := tags[tag]
	if !ok {
		return "", fmt.Errorf("the tag %q is not in %q", tag, from)
	}
	root := x.w.seed(releasesFolder+digestOf(from, tag)[:16], files)
	x.w.unopened[root] = true // the Tree reads it once it is opened, as host/fs's does
	return root, nil
}

// Fetched answers the root Fetch placed for the tag of from, while the
// world holds it, and port.ErrNotFetched when no Fetch placed it. A source
// with no seeded release is a call the test did not seed.
func (x remotePort) fetched(_ context.Context, from, tag string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.Fetched"); err != nil {
		return "", err
	}
	if from == "" || tag == "" {
		return "", errors.New("a fetched release is named by a source and a tag")
	}
	if _, ok := x.w.releases[from]; !ok {
		return "", x.w.unseeded("Remote.Fetched", "the source %q has no seeded release; call SeedRelease", from)
	}
	root := model.Root(releasesFolder + digestOf(from, tag)[:16])
	if x.w.roots[root] == nil {
		return "", fmt.Errorf("%w: the tag %q of %q was not fetched", port.ErrNotFetched, tag, from)
	}
	return root, nil
}

// TagInfo answers what SeedTag made of the tag of from, while the world holds
// the release Fetch placed, and port.ErrNotFetched when no Fetch placed it. A
// tag SeedTag never made is lightweight, at a commit named by its seeded
// files, so a release re-seeded with other files is at another commit.
func (x remotePort) tagInfo(_ context.Context, from, tag string) (model.TagInfo, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.TagInfo"); err != nil {
		return model.TagInfo{}, err
	}
	if from == "" || tag == "" {
		return model.TagInfo{}, errors.New("a tag is named by a source and a tag")
	}
	if _, ok := x.w.releases[from][tag]; !ok {
		return model.TagInfo{}, x.w.unseeded("Remote.TagInfo", "the source %q has no seeded release; call SeedRelease", from)
	}
	if x.w.roots[model.Root(releasesFolder+digestOf(from, tag)[:16])] == nil {
		return model.TagInfo{}, fmt.Errorf("%w: the tag %q of %q was not fetched", port.ErrNotFetched, tag, from)
	}
	return x.w.tagSays(from, tag), nil
}

// tagSays is what the seeded tag of from says. The caller holds the world.
func (w *World) tagSays(from, tag string) model.TagInfo {
	if info, ok := w.tagInfos[from][tag]; ok {
		return info
	}
	files := w.releases[from][tag]
	var parts []string
	for _, p := range slices.Sorted(maps.Keys(files)) {
		parts = append(parts, p, files[p])
	}
	return model.TagInfo{Commit: digestOf(parts...)[:40]}
}

// Sum is the fake's digest of the tree at root: "t2:" and the hex of each
// file's path and bytes, in path order, .git and what is beneath it left out.
// It is not treesum's listing, which the host adapter's own test holds; it
// moves with any byte or path of the tree, which is what a core test reads.
func (x remotePort) Sum(_ context.Context, root model.Root) (string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.Sum"); err != nil {
		return "", err
	}
	t := x.w.roots[root]
	if t == nil {
		return "", x.w.unseeded("Remote.Sum", "the root %q is not seeded", root)
	}
	return TreeSum(t.files), nil
}

// SumFiles is Sum's fingerprint of the tree at root, and the digest of each
// file it covers.
func (x remotePort) SumFiles(_ context.Context, root model.Root) (model.TreeSum, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.SumFiles"); err != nil {
		return model.TreeSum{}, err
	}
	t := x.w.roots[root]
	if t == nil {
		return model.TreeSum{}, x.w.unseeded("Remote.SumFiles", "the root %q is not seeded", root)
	}
	files := map[string]string{}
	for p, text := range t.files {
		if p != ".git" && !strings.HasPrefix(p, ".git/") {
			files[p] = digest.Hex([]byte(text))
		}
	}
	return model.TreeSum{Root: root, Fingerprint: TreeSum(t.files), Files: files}, nil
}

// TreeSum is the fingerprint Remote.Sum gives a tree of files: "t2:" and the
// digest of each file's path and bytes, in path order, .git and what is
// beneath it left out.
func TreeSum(files map[string]string) string {
	var parts []string
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if p == ".git" || strings.HasPrefix(p, ".git/") {
			continue
		}
		parts = append(parts, p, files[p])
	}
	return "t2:" + digestOf(parts...)
}

// Discard removes the root Fetch or Medium.Fill placed, a folder below
// /cache/releases/, from the world. A root outside it matches port.ErrOutside and removes
// nothing; a placed root this Discard removed before is nil, and one never
// placed is a call the test did not seed.
func (x remotePort) Discard(_ context.Context, root model.Root) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.Discard"); err != nil {
		return err
	}
	name, ok := strings.CutPrefix(string(root), releasesFolder)
	long := 16
	if filled, is := strings.CutPrefix(name, "filled/"); is {
		name, long = filled, 64
	}
	if !ok || len(name) != long || strings.Trim(name, "0123456789abcdef") != "" {
		return fmt.Errorf("%w: %s is not a folder Fetch placed in the releases cache, and nothing is removed", port.ErrOutside, root)
	}
	if x.w.roots[root] == nil && !x.w.gone[root] {
		return x.w.unseeded("Remote.Discard", "the root %s was never placed by Fetch", root)
	}
	delete(x.w.roots, root)
	delete(x.w.unopened, root)
	x.w.gone[root] = true
	return nil
}

// releasesFolder is the world's releases cache, the folder Fetch places in.
const releasesFolder = "/cache/releases/"

func (x remotePort) TagFolder(_ context.Context, root model.Root, folder, name, message string) (model.FolderTag, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.TagFolder"); err != nil {
		return model.FolderTag{}, err
	}
	r, err := x.w.repoOf("Remote.TagFolder", root)
	if err != nil {
		return model.FolderTag{}, err
	}
	src := x.w.roots[model.Root(folder)]
	if src == nil {
		return model.FolderTag{}, x.w.unseeded("Remote.TagFolder", "the folder %q is not seeded", folder)
	}
	if message == "" || name == "" {
		return model.FolderTag{}, errors.New("a tag needs a name and a message")
	}
	if r.Who == nil {
		return model.FolderTag{}, errors.New("git config sets no user.name, so there is no one to name as who")
	}
	if _, ok := r.Tags[name]; ok {
		return model.FolderTag{}, fmt.Errorf("the tag %s is already there, and is left as it is: %w", name, fs.ErrExist)
	}
	parent := r.Heads["HEAD"].Commit
	tree := digestOf(append([]string{"tree"}, flatFiles(src.files)...)...)[:40]
	commit := digestOf("commit", tree, parent, message)[:40]
	made := model.FolderTag{Tag: name, Object: digestOf("tag", name, commit, message)[:40], Commit: commit, Tree: tree, Parent: parent}
	if r.Tags == nil {
		r.Tags = map[string]Rev{}
	}
	r.Tags[name] = Rev{Commit: commit, Files: maps.Clone(src.files)}
	x.w.repos[root] = r
	x.w.Tags = append(x.w.Tags, TagMade{Root: root, Folder: folder, Made: made, Message: message})
	return made, nil
}

// flatFiles is files as path, content, path, content, in path order.
func flatFiles(files map[string]string) []string {
	var parts []string
	for _, p := range slices.Sorted(maps.Keys(files)) {
		parts = append(parts, p, files[p])
	}
	return parts
}

// SeedTool makes the tool locatable, answering found: the Steps fake finds
// a grant's program by its id here.
func (w *World) SeedTool(tool string, found model.Found) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tools[tool] = found
}

// SandboxReaches makes a Prepare that asks for level reach only reached, a
// lower level, as a platform that has no more would.
func (w *World) SandboxReaches(asked, reached model.Level) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reach[asked] = reached
}

// SandboxMissing makes a Prepare that asks for level answer ErrUnavailable.
func (w *World) SandboxMissing(level model.Level) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.missing[level] = true
}

// SandboxHoldsAll makes Floor answer sandboxed, as the setting netblock does.
func (w *World) SandboxHoldsAll() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.holdsAll = true
}

type sandboxPort struct{ w *World }

// Floor is sandboxed once SandboxHoldsAll was called.
func (x sandboxPort) Floor() model.Level {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if x.w.holdsAll {
		return model.Sandboxed
	}
	return model.Isolated
}

func (x sandboxPort) Prepare(_ context.Context, p model.Prepare) (model.Scratch, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if p.Level != model.Isolated && p.Level != model.Sandboxed {
		return model.Scratch{}, fmt.Errorf("the level %q is neither isolated nor sandboxed", p.Level)
	}
	if x.w.missing[p.Level] {
		return model.Scratch{}, fmt.Errorf("no %s level here: %w", p.Level, port.ErrUnavailable)
	}
	if p.Seconds < 0 || p.MemoryMiB < 0 {
		return model.Scratch{}, fmt.Errorf("a limit of %d seconds or %d MiB is below none", p.Seconds, p.MemoryMiB)
	}
	files := map[string]string{}
	for _, f := range append(slices.Clone(p.Fixtures), p.Config...) {
		if err := inside(f.Path); err != nil || f.Path == "" {
			return model.Scratch{}, firstErr(err, errors.New("a file is named by a path"))
		}
		if err := placeable(files, f.Path); err != nil {
			return model.Scratch{}, err
		}
		files[f.Path] = string(f.Data)
	}
	for _, l := range append([]model.Link{p.Resolve}, p.Above...) {
		if l == (model.Link{}) {
			continue
		}
		if err := inside(l.Path); err != nil || l.Path == "" || !hostAbs(l.Dir) {
			return model.Scratch{}, firstErr(err, errors.New("a link is placed at a path, to an absolute folder"))
		}
		if err := placeable(files, l.Path); err != nil {
			return model.Scratch{}, err
		}
	}
	level := p.Level
	if r, ok := x.w.reach[p.Level]; ok {
		level = r
	}
	x.w.scratch++
	dir := ScratchDir(x.w.scratch)
	x.w.seed(dir, files)
	x.w.Prepared = append(x.w.Prepared, p)
	return model.Scratch{Dir: dir, Root: model.Root(dir), Level: level, Seconds: bound(p.Seconds, FakeSeconds), MemoryMiB: p.MemoryMiB}, nil
}

// hostAbs is whether d, a slash-separated host folder (model.Link's Dir), is
// absolute: in the port's slash form (a fake's /repo/deps) or in this
// system's own, C:/Users/... on Windows, which package path reads as
// relative, as the adapter reads it (filepath.IsAbs after FromSlash).
func hostAbs(d string) bool {
	return path.IsAbs(d) || filepath.IsAbs(filepath.FromSlash(d))
}

// scratchRoot is the folder the fake's scratch folders are made in:
// slash-separated, and absolute in this system's form, as the adapter's are
// (C:/scratch where a path names a volume, /scratch where it does not), so the
// contract's check of an absolute folder holds of the fake on every system.
// Abs fails only where the working folder cannot be read; the slash form is
// then kept, and the contract's check says so.
func scratchRoot() string {
	abs, err := filepath.Abs(filepath.FromSlash("/scratch"))
	if err != nil {
		return "/scratch"
	}
	return filepath.ToSlash(abs)
}

// ScratchDir is the folder the fake sandbox's n-th Prepare makes, counted
// from 1, for a test that scripts a tool by the folder it runs in.
func ScratchDir(n int) string { return fmt.Sprintf("%s/%d", scratchRoot(), n) }

// FakeSeconds is the fake sandbox's own deadline, for a Prepare that asks
// for 0. Like the adapter, it has no memory limit of its own: a Prepare that
// asks for 0 MiB is held to none.
const FakeSeconds = 60

// bound is v, or b for a v of 0.
func bound(v, b int) int {
	if v == 0 {
		return b
	}
	return v
}

// placeable refuses p where files already holds it, a file above it, or a
// file below it: one place holds one file.
func placeable(files map[string]string, p string) error {
	for f := range files {
		if f == p || strings.HasPrefix(f, p+"/") || strings.HasPrefix(p, f+"/") {
			return fmt.Errorf("two files of the run are placed at %q and %q", f, p)
		}
	}
	return nil
}

func (x sandboxPort) Release(s model.Scratch) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if reflect.DeepEqual(s, model.Scratch{}) || !absolute(s.Dir) {
		return fmt.Errorf("release: %q is no scratch folder", s.Dir)
	}
	// A folder the Tree holds open is not removed, as Windows refuses it.
	for r := range x.w.held {
		if string(r) == s.Dir || strings.HasPrefix(string(r), s.Dir+"/") {
			return fmt.Errorf("release: %s is held open by the Tree", r)
		}
	}
	delete(x.w.roots, model.Root(s.Dir))
	delete(x.w.stopped, model.Root(s.Dir))
	return nil
}

// Works is whether the test left the sandboxed level there.
func (x sandboxPort) Works(ctx context.Context) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if x.w.missing[model.Sandboxed] {
		return fmt.Errorf("no %s level here: %w", model.Sandboxed, port.ErrUnavailable)
	}
	return ctx.Err()
}

// Sweep removes every folder Prepare made whose run StopScratch stopped, as
// the adapter removes every scratch folder no run holds, and answers how
// many, and the folders it left because a run still holds them, sorted.
func (x sandboxPort) Sweep() (int, []string, error) {
	n, inUse := x.left(true)
	return n, inUse, nil
}

// Left counts the folders Sweep would remove, and removes none.
func (x sandboxPort) Left() (int, error) {
	n, _ := x.left(false)
	return n, nil
}

func (x sandboxPort) left(remove bool) (int, []string) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	n, inUse := 0, []string(nil)
	for r := range x.w.roots {
		if path.Dir(string(r)) != scratchRoot() {
			continue
		}
		if !x.w.stopped[r] {
			inUse = append(inUse, string(r))
			continue
		}
		if remove {
			delete(x.w.roots, r)
			delete(x.w.stopped, r)
		}
		n++
	}
	slices.Sort(inUse)
	return n, inUse
}

// StopScratch stops the run that holds the scratch folder s, as a run that
// ends without its Release: the folder stays, and no run holds it, so a
// Sweep removes it.
func (w *World) StopScratch(s model.Scratch) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped == nil {
		w.stopped = map[model.Root]bool{}
	}
	w.stopped[model.Root(s.Dir)] = true
}

// Scratch is every file in the folder a Sandbox.Prepare answered, sorted,
// and whether the folder is there: false once it was released.
func (w *World) Scratch(s model.Scratch) ([]string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	t, ok := w.roots[model.Root(s.Dir)]
	if !ok {
		return nil, false
	}
	return slices.Sorted(maps.Keys(t.files)), true
}
