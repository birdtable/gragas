package git

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/treesum"
	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/digest"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The Remote methods. Each checks what the caller hands it on its
// parsed form before anything runs, and runs only gragas's verbs (verbs.go)
// and gitrun's readers; each write runs with core.hooksPath at an empty
// folder of the run's own, so no hook runs.
// None of them pushes, and none stages a path that was not named.

// errNoChange is a commit whose named paths hold what HEAD holds.
var errNoChange = errors.New("the path holds what HEAD holds, so there is nothing to commit")

// fetch fetches the tag of the repository at from into the releases cache
// and answers the folder holding the files of its commit. from is an
// absolute path to a repository or a bare mirror on this machine, or an
// https:// or ssh:// URL; any other form is refused. Before
// anything runs, a path's source and its git dir are held to this account
// or root (holdSource), and that git dir is what git is handed, with
// upload-pack --strict, so git opens it and no folder beside it; a host's
// helper or ssh, and its known_hosts, are walked (transport). The fetch
// runs with every protocol but its own refused, no git config of the
// account's, no credential helper but the one the settings name, every
// object checked, and no gc (verbs.go).
// The tag is fetched to the same name in a bare repository of the cache,
// which never moves a tag it already holds, and its tree is read through
// the listing, which refuses a path that climbs, names .git or is no plain
// name. A tree whose attributes name export-ignore or export-subst is
// refused, and the files are unpacked from one git archive of the commit,
// held entry by entry to the listing's regular files (archive.go); a link
// in the tree is refused, and a submodule is not written. The files
// go to a folder of their own, named by the commit, which is renamed into
// place whole, so a failure changes nothing in the cache and a tag fetched
// again is answered as it is.
func (g *Git) fetch(ctx context.Context, from, tag string) (_ model.Root, err error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return "", err
	}
	t, err := parseTag(tag)
	if err != nil {
		return "", err
	}
	if root, ok, err := g.fetchedFolderSource(ctx, from, src, t); ok || err != nil {
		return root, err
	}
	fetch, vals, err := g.transport(ctx, src)
	if err != nil {
		return "", err
	}
	if g.cfg.Releases == "" {
		return "", errors.New("the adapter was made with no releases cache, so nothing can be fetched")
	}
	rels, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return "", fmt.Errorf("the releases cache: %w", err)
	}
	sum := digest.Sum([]byte(src.text))
	name := hex.EncodeToString(sum[:16])
	repo := filepath.Join(rels.text, name+".git")
	cache, err := g.openCache(rels.text)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, cache.Close()) }()
	if err := private(cache, name+".git"); err != nil {
		return "", g.failed("the releases cache could not be made", err)
	}
	w, err := newWork(nil, rels.text)
	if err != nil {
		return "", g.failed("the releases cache could not be written", err)
	}
	defer g.done(w, &err)
	g.noteFetch(from, t.text)
	if err := g.releaseReceived(ctx, cacheRepository{cache, name, repo}, w, remoteFetch{fetch, src, append(vals, t)}, t); err != nil {
		return "", err
	}
	ref, err := parseRev("refs/tags/" + t.text)
	if err != nil {
		return "", err
	}
	commit, err := g.cacheResolve(ctx, repo, ref)
	if err != nil {
		return "", err
	}
	files, err := g.cacheTree(ctx, repo, commit)
	if err != nil {
		return "", err
	}
	folder := filepath.Join(rels.text, name, commit.text)
	if there, err := g.filled(folder); err != nil {
		return "", err
	} else if there {
		return model.Root(folder), nil
	}
	if err := g.noExportAttrs(ctx, repo, files); err != nil {
		return "", err
	}
	if err := g.dropEmpty(cache, name, folder); err != nil {
		return "", err
	}
	if err := g.unpack(cache, name, folder, g.placeFiles(ctx, w, repo, commit, regular(files))); err != nil {
		return "", err
	}
	return model.Root(folder), nil
}

// errReleaseTime ends a release's fetch that took releaseTime.
var errReleaseTime = errors.New("the release's fetch took its whole time")

// releaseReceived is received of the release tag t, the whole of it held to
// g.release: git's own deadline of the fetch from the source is no shorter,
// so it is this one limit that ends it.
func (g *Git) releaseReceived(ctx context.Context, r cacheRepository, w work, f remoteFetch, t value) error {
	// gitrun scales a verb's deadline by its own wait over deadline, so a
	// test's shorter wait leaves git's own limit past the one below
	f.v.v.Long, f.v.v.Deadline = false, releaseTime
	land := landTag(t)
	if g.cfg.Parent {
		f.v, land.v = withParent(f.v), withParent(land.v)
	}
	within, cancel := context.WithTimeoutCause(ctx, g.release, errReleaseTime)
	defer cancel()
	err := g.received(within, r, w, f, land)
	if rf, ok := errors.AsType[*Refused](err); err == nil || ok && rf != nil || !errors.Is(context.Cause(within), errReleaseTime) {
		return err
	}
	out := g.late(model.ErrFetchLate, model.ErrFetchLate.Error()+": git fetch of the tag "+t.text,
		fmt.Errorf("the fetch did not end before the deadline (%s): %w", spoken(g.release), err))
	if failed, ok := errors.AsType[*Failed](out); ok {
		failed.deadline = true
	}
	return out
}

// noteFetch says that the release tag names is about to be fetched from
// from, and how long that may take, with what Say hides of the line hidden.
func (g *Git) noteFetch(from, tag string) {
	if g.cfg.Note == nil {
		return
	}
	line := "fetching release " + strings.TrimPrefix(tag, "v") + " of " + from + "; this may take up to " + spoken(g.release)
	if g.cfg.Say != nil {
		line = g.cfg.Say(line)
	}
	g.cfg.Note(line)
}

// spoken is d as a line says it: in minutes where it is two whole ones or
// more.
func spoken(d time.Duration) string {
	if d >= 2*time.Minute && d%time.Minute == 0 {
		return strconv.Itoa(int(d/time.Minute)) + " minutes"
	}
	return d.String()
}

// noSmartProtocol says of a source that its host serves files alone.
const noSmartProtocol = "does not serve git's smart protocol, which gragas needs"

// errNoSmartProtocol marks the failure of a fetch from such a host.
var errNoSmartProtocol = errors.New(noSmartProtocol)

// fetched names what the fetch v with vals brings: the tip, for a verb tipOf
// made, and otherwise the tag, vals' last.
func fetched(v verb, vals []value) string {
	if strings.Contains(v.v.Name, "-tip") {
		return "the tip of the default branch"
	}
	return "the tag " + vals[len(vals)-1].text
}

// fetchInto runs fetch into the cache's repo with vals, its source last or
// before its tag: a fetch from a host with no credential helper has the run's
// own empty folder as its HOME, so it reads no account's config, and an ssh
// fetch may ask the account's agent. A host key ssh does not know is refused with the
// known_hosts line that fixes it. A failure names what was fetched: the
// tip, for a verb tipOf made, and otherwise the tag, vals' last.
func (g *Git) fetchInto(ctx context.Context, repo string, w work, fetch verb, src value, vals []value) error {
	what := fetched(fetch, vals)
	in, ssh := g.fetchInput(w, fetch)
	if _, err := g.run(ctx, repo, fetch, in, vals...); err != nil {
		if ssh && hostKeyUnknown(err) {
			host, port := hostOf(src.text)
			return knownHosts(host, port).refused("ssh found that the account's known_hosts holds no key, or another key, for the host " + host + " (port " + cmp.Or(port, "22") + ")")
		}
		if errors.Is(err, gitrun.ErrDeadline) {
			return g.late(model.ErrFetchLate, model.ErrFetchLate.Error()+": git fetch of "+what, err)
		}
		if dumbHost(err) {
			return g.late(errNoSmartProtocol, "git fetch of "+what+" failed: the source "+noSmartProtocol+"; use an address of it that does", err)
		}
		return g.answer("git fetch of "+what+" failed", err)
	}
	return nil
}

// fetched answers the folder fetch placed for the tag of from, from the
// releases cache alone: the source is judged as Fetch judges it, and its
// cache repository is asked which commit the tag names, a local read that
// reaches no host. A cache with no repository of from, no such tag or no
// folder of its commit, or an empty one, is port.ErrNotFetched. Nothing is
// made or written.
func (g *Git) fetched(ctx context.Context, from, tag string) (model.Root, error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return "", err
	}
	t, err := parseTag(tag)
	if err != nil {
		return "", err
	}
	if g.cfg.Releases == "" {
		return "", errors.New("the adapter was made with no releases cache, so nothing was fetched into one")
	}
	rels, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return "", fmt.Errorf("the releases cache: %w", err)
	}
	if root, ok, err := g.cachedFolder(from, src, t); ok || err != nil {
		return root, err
	}
	sum := digest.Sum([]byte(src.text))
	name := hex.EncodeToString(sum[:16])
	repo := filepath.Join(rels.text, name+".git")
	if _, err := os.Lstat(filepath.Join(repo, "HEAD")); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: no release of %s is in the cache", port.ErrNotFetched, clip(g.cfg.Say, []byte(from)))
	}
	cache, err := g.openCache(rels.text)
	if err != nil {
		return "", err
	}
	if err := cache.Close(); err != nil {
		return "", g.failed("the releases cache could not be read", err)
	}
	ref, err := parseRev("refs/tags/" + t.text)
	if err != nil {
		return "", err
	}
	// a run that reads the cache another run filled has the git's band
	// read by gitrun, before the first verb that reads objects
	commit, err := g.cacheResolve(ctx, repo, ref)
	if m, ok := errors.AsType[*Missing](err); ok && m != nil {
		return "", fmt.Errorf("%w: the tag %s of %s is not in the cache", port.ErrNotFetched, tag, clip(g.cfg.Say, []byte(from)))
	}
	if err != nil {
		return "", err
	}
	folder := filepath.Join(rels.text, name, commit.text)
	if there, err := g.filled(folder); err != nil {
		return "", err
	} else if !there {
		return "", fmt.Errorf("%w: the tag %s of %s has no folder in the cache", port.ErrNotFetched, tag, clip(g.cfg.Say, []byte(from)))
	}
	return model.Root(folder), nil
}

// tagInfo answers the commit and the message of the tag of from, as the
// releases cache holds them: the source is judged as Fetch judges it, and
// the tag is read in the cache's own repository by gitrun's TagMessage, so
// it reaches no host and writes nothing. A cache with no repository of from or
// no such tag is port.ErrNotFetched. A lightweight tag is answered with
// Annotated false and no message.
func (g *Git) tagInfo(ctx context.Context, from, tag string) (model.TagInfo, error) {
	src, err := parseSource(g.cfg.Say, from)
	if err != nil {
		return model.TagInfo{}, err
	}
	t, err := parseTag(tag)
	if err != nil {
		return model.TagInfo{}, err
	}
	if g.cfg.Releases == "" {
		return model.TagInfo{}, errors.New("the adapter was made with no releases cache, so nothing was fetched into one")
	}
	if _, ok, err := g.cachedFolder(from, src, t); ok || err != nil {
		return model.TagInfo{Folder: ok}, err
	}
	rels, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return model.TagInfo{}, fmt.Errorf("the releases cache: %w", err)
	}
	sum := digest.Sum([]byte(src.text))
	repo := filepath.Join(rels.text, hex.EncodeToString(sum[:16])+".git")
	if _, err := os.Lstat(filepath.Join(repo, "HEAD")); errors.Is(err, fs.ErrNotExist) {
		return model.TagInfo{}, fmt.Errorf("%w: no release of %s is in the cache", port.ErrNotFetched, clip(g.cfg.Say, []byte(from)))
	}
	ref, err := parseRev("refs/tags/" + t.text)
	if err != nil {
		return model.TagInfo{}, err
	}
	commit, err := g.cacheResolve(ctx, repo, ref)
	if m, ok := errors.AsType[*Missing](err); ok && m != nil {
		return model.TagInfo{}, fmt.Errorf("%w: the tag %s of %s is not in the cache", port.ErrNotFetched, tag, clip(g.cfg.Say, []byte(from)))
	}
	if err != nil {
		return model.TagInfo{}, err
	}
	return g.tagAt(ctx, repo, ref, commit)
}

// tagAt is what the tag at ref in repo, a bare repository of gragas's own,
// says, with commit the one it names: the tag object's type and its bytes are
// all it reads.
func (g *Git) tagAt(ctx context.Context, repo string, ref, commit value) (model.TagInfo, error) {
	typ, err := g.run(ctx, repo, verbCacheTagType(), input{}, ref)
	if err != nil {
		return model.TagInfo{}, g.answer("git cat-file of the fetched tag failed", err)
	}
	if strings.TrimSpace(string(typ)) != "tag" {
		return model.TagInfo{Commit: commit.text}, nil
	}
	raw, err := g.run(ctx, repo, verbCacheTagObject(), input{}, ref)
	if err != nil {
		return model.TagInfo{}, g.answer("git could not read the tag's message", err)
	}
	head, msg, ok := strings.Cut(string(raw), "\n\n")
	if !ok || strings.ContainsRune(head+msg, 0) {
		return model.TagInfo{}, g.failed("git cat-file printed what it does not print", errors.New("a tag object with no message or a NUL"))
	}
	return model.TagInfo{Commit: commit.text, Message: msg, Annotated: true}, nil
}

// The caps of a release's tree, held where it is fetched and by Sum: a
// rulebook with its plugin modules is some 5,000 files and 150 MiB, and a
// tree past either cap is refused, so a hostile release cannot fill the disk
// or make a walk run without end.
const (
	releaseEntries = 20_000
	releaseBytes   = 256 << 20
)

// Sum answers the fingerprint of SumFiles' walk: the content hash a pinned
// release names.
func (g *Git) Sum(ctx context.Context, root model.Root) (string, error) {
	sum, err := g.SumFiles(ctx, root)
	return sum.Fingerprint, err
}

// SumFiles answers go-files' treesum digest of the folder at root and the
// digest of each file in the listing it hashes, with .git and what is beneath
// it left out and the walk capped at releaseEntries and
// releaseBytes. root is the slash
// form a model.Root has on every system, turned to this system's own
// (filepath.FromSlash) and then held to an absolute, clean path.
func (g *Git) SumFiles(_ context.Context, root model.Root) (sum model.TreeSum, err error) {
	dir, err := parsePath(g.cfg.Say, filepath.FromSlash(string(root)))
	if err != nil {
		return model.TreeSum{}, err
	}
	tree, err := os.OpenRoot(dir.text)
	if err != nil {
		return model.TreeSum{}, fmt.Errorf("sum the release folder: %w", err)
	}
	defer func() { err = errors.Join(err, tree.Close()) }()
	skip := func(rel string) bool { return rel == ".git" || strings.HasPrefix(rel, ".git/") }
	fingerprint, listing, err := treesum.Sum(tree, ".", treesum.Caps{Entries: releaseEntries, Bytes: releaseBytes, Skip: skip})
	if err != nil {
		return model.TreeSum{}, fmt.Errorf("sum the release folder: %w", err)
	}
	return model.TreeSumOf(root, fingerprint, listing), nil
}

// Discard removes the folder Fetch placed at root from the releases cache,
// by go-files' confine.RemoveAll in a root of the cache, so a link met in it
// is removed as the link and never walked into. root is held first to the
// form Fetch places, the source's folder and a commit's name below the
// cache, or to the form Fill places, and then by confine.Below to the cache itself, by file ID, so a
// link or another spelling never leads the removal out. Anything else is
// refused by name, matching port.ErrOutside, before anything is opened or
// removed. A placed folder that is gone is nil; the cache's repository and
// its tags are left, so a later Fetch places the files again. Config.LetGo is
// told of the folder first, whether it is there or gone.
func (g *Git) Discard(_ context.Context, root model.Root) error {
	dir, err := parsePath(g.cfg.Say, filepath.FromSlash(string(root)))
	if err != nil {
		return err
	}
	if g.cfg.Releases == "" {
		return errors.New("the adapter was made with no releases cache, so nothing can be discarded from one")
	}
	rels, err := parsePath(g.cfg.Say, g.cfg.Releases)
	if err != nil {
		return fmt.Errorf("the releases cache: %w", err)
	}
	outside := fmt.Errorf("%w: %s is not a folder Fetch placed in the releases cache %s, and nothing is removed", port.ErrOutside, dir.text, rels.text)
	if rel, err := filepath.Rel(rels.text, dir.text); err != nil || !placed(rel) {
		return outside
	}
	if _, err := os.Lstat(dir.text); errors.Is(err, fs.ErrNotExist) {
		return g.letGo(dir.text)
	}
	name, err := confine.Below(rels.text, dir.text)
	if err != nil || !placed(name) {
		return outside
	}
	if err := g.letGo(dir.text); err != nil {
		return err
	}
	cache, err := g.openCache(rels.text)
	if err != nil {
		return err
	}
	if err := errors.Join(confine.RemoveAll(cache, name), cache.Close()); err != nil {
		return g.failed("the folder "+dir.text+" could not be removed from the releases cache", err)
	}
	return nil
}

// letGo tells Config.LetGo that dir is about to be removed.
func (g *Git) letGo(dir string) error {
	if g.cfg.LetGo == nil {
		return nil
	}
	if err := g.cfg.LetGo(dir); err != nil {
		return g.failed("the folder "+dir+" is still held open, and is not removed from the releases cache", err)
	}
	return nil
}

// placed says whether rel, a path below the releases cache, has the form of
// a folder Fetch places: the source's folder, 32 lowercase hex digits, and
// in it the commit's full name, 40 or 64 of them. Or it has the form of a
// filled copy's (placedFill).
func placed(rel string) bool {
	src, commit, ok := strings.Cut(filepath.ToSlash(rel), "/")
	if ok && placedFill(src, commit) {
		return true
	}
	if ok && len(src) == 32 && lowerHex(src) && placedTree(commit) {
		return true
	}
	return ok && len(src) == 32 && lowerHex(src) && (len(commit) == 40 || len(commit) == 64) && lowerHex(commit)
}

// slashClean is whether s, slash-separated, has a first slash and a clean
// slash path after it (fs.ValidPath), the pin's rule for a release's path:
// what comes before the slash is the root as this system spells it, and is
// filepath's to judge.
func slashClean(s string) bool {
	_, rest, rooted := strings.Cut(s, "/")
	return rooted && fs.ValidPath(rest)
}

// lowerHex says whether s is lowercase hexadecimal digits alone.
func lowerHex(s string) bool {
	return strings.Trim(s, "0123456789abcdef") == ""
}

// parseSource checks where a release is fetched from: an absolute, clean
// path, or an https:// or ssh:// URL as parseURL holds one. A path comes as
// the pin writes it, slash-separated, and is judged in this system's form
// (filepath.FromSlash), so it is the folder this system names by it; its
// slash form (filepath.ToSlash, so a path this system spells with its own
// separator is judged the same) must be clean too, by the pin's own rule: what follows its first
// slash is a clean slash path (fs.ValidPath: no empty, . or .. step), so a
// doubled slash at the start, which a system may read as a share or a device,
// is refused as the pin refuses it. Anything else, a transport helper's <name>::, http://, file://,
// a relative path or host:path, is refused, and quoted only when it may be
// shown (model.SecretFault). A refusal matches port.ErrSourceForm.
func parseSource(say func(string) string, from string) (value, error) {
	v, err := sourceValue(say, from)
	if err != nil {
		return value{}, marked{err, port.ErrSourceForm}
	}
	return v, nil
}

// marked is an error of the source with the port's mark on it: its words and
// causes are err's, and it matches mark too.
type marked struct{ err, mark error }

func (e marked) Error() string { return e.err.Error() }

func (e marked) Unwrap() []error { return []error{e.err, e.mark} }

// sourceValue is parseSource before its refusals are marked.
func sourceValue(say func(string) string, from string) (value, error) {
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return parseURL(say, from)
	}
	v, err := parsePath(say, filepath.FromSlash(from))
	if err != nil || strings.Contains(from, "::") || !slashClean(filepath.ToSlash(from)) {
		const takes = "a release is fetched from an absolute path on this machine or an https:// or ssh:// URL"
		if fault := model.SecretFault(from); fault != "" {
			return value{}, fmt.Errorf("%s: %s", takes, notShown(fault))
		}
		return value{}, fmt.Errorf("%s, and %q is none", takes, clip(say, []byte(from)))
	}
	return v, nil
}

// transport answers the verb that fetches from src and the values of its
// slots before the tag, once every path it runs or reads is checked, and
// before anything runs. A path is held as holdSource holds it. An https://
// host is fetched with no credential, or with the helper programs.credential
// names and no other; an ssh:// host through the ssh programs.ssh names,
// with the account's known_hosts. A helper or ssh path is walked as git is,
// and refused when its setting or the path it resolves to cannot go in one
// pair of single quotes.
func (g *Git) transport(ctx context.Context, src value) (verb, []value, error) {
	switch {
	case src.kind == kindPath:
		gitDir, err := g.holdSource(ctx, src)
		if err != nil {
			return verb{}, nil, err
		}
		held, err := parsePath(g.cfg.Say, gitDir)
		if err != nil {
			return verb{}, nil, fmt.Errorf("the git dir of the source: %w", err)
		}
		return verbFetch(), []value{held}, nil
	case strings.HasPrefix(src.text, "https://") && g.cfg.Credential == "":
		ca, err := g.caValues()
		if err != nil {
			return verb{}, nil, err
		}
		return g.verbFetchHTTPS(), append(ca, src), nil
	case strings.HasPrefix(src.text, "https://"):
		helper, err := g.shellPath(ctx, credentialHelper(), g.cfg.Credential)
		if err != nil {
			return verb{}, nil, err
		}
		line, err := helperLine(g.cfg.Say, helper)
		if err != nil {
			return verb{}, nil, credentialHelper().refused(err.Error())
		}
		ca, err := g.caValues()
		if err != nil {
			return verb{}, nil, err
		}
		return g.verbFetchHelper(), append(ca, line, src), nil
	}
	ssh, err := g.shellPath(ctx, sshProgram(), g.cfg.SSH)
	if err != nil {
		return verb{}, nil, err
	}
	s := knownHosts(hostOf(src.text))
	kh, err := g.knownHostsFile(ctx, s)
	if err != nil {
		return verb{}, nil, err
	}
	line, err := sshLine(g.cfg.Say, ssh, kh)
	if err != nil {
		return verb{}, nil, s.refused(err.Error())
	}
	return verbFetchSSH(), []value{line, src}, nil
}

// listing is the transport a listing of the tags at the URL src runs over,
// for go-gitrun's RemoteRefsOf: the pairs transport's fetch of src runs
// with, after the same checks and before anything runs. An https:// host
// takes httpConfig, with no credential or with the helper
// programs.credential names; an ssh:// host the ssh programs.ssh names,
// with the account's known_hosts. RemoteRefsOf adds gitrun's resets before
// them, and reads no configuration and no home of the account's.
func (g *Git) listing(ctx context.Context, src value) (gitrun.Transport, error) {
	if strings.HasPrefix(src.text, "https://") {
		cfg := httpConfig()
		ca, err := g.caValues()
		if err != nil {
			return gitrun.Transport{}, err
		}
		for _, v := range ca {
			cfg = append(cfg, "http.sslCAInfo="+v.text)
		}
		if g.cfg.Credential != "" {
			helper, err := g.shellPath(ctx, credentialHelper(), g.cfg.Credential)
			if err != nil {
				return gitrun.Transport{}, err
			}
			line, err := helperLine(g.cfg.Say, helper)
			if err != nil {
				return gitrun.Transport{}, credentialHelper().refused(err.Error())
			}
			cfg = append(cfg, "credential.helper="+line.text)
		}
		return gitrun.Transport{Transports: []string{"https"}, Config: cfg}, nil
	}
	ssh, err := g.shellPath(ctx, sshProgram(), g.cfg.SSH)
	if err != nil {
		return gitrun.Transport{}, err
	}
	s := knownHosts(hostOf(src.text))
	kh, err := g.knownHostsFile(ctx, s)
	if err != nil {
		return gitrun.Transport{}, err
	}
	line, err := sshLine(g.cfg.Say, ssh, kh)
	if err != nil {
		return gitrun.Transport{}, s.refused(err.Error())
	}
	return gitrun.Transport{Transports: []string{"ssh"}, Config: []string{"ssh.variant=ssh", "core.sshCommand=" + line.text}}, nil
}

// caValues is the value of the test's CA file an https fetch's httpPairs
// names, in a test of this package that set one (WithCA), and none in any
// other binary.
func (g *Git) caValues() ([]value, error) {
	ca := g.testCA()
	if ca == "" {
		return nil, nil
	}
	v, err := parsePath(g.cfg.Say, ca)
	if err != nil {
		return nil, fmt.Errorf("the test's CA: %w", err)
	}
	return []value{v}, nil
}

// shellPath answers set, the path s names, walked as git is, when it
// and the path it resolves to can each go in one pair of single quotes.
func (g *Git) shellPath(ctx context.Context, s subject, set string) (string, error) {
	s.at = g.cfg.SettingsFile
	if unquotable(set) {
		return "", s.refused(s.setting + " is " + strconv.Quote(set) + ", which holds a single quote or a control character, and git hands it to its shell")
	}
	path, err := g.trusted(s, set)
	if err != nil {
		return "", err
	}
	if _, err := quoted(g.cfg.Say, path); err != nil {
		return "", s.refused(s.setting + " resolves to " + strconv.Quote(path) + ", which holds a single quote or a control character, and git hands it to its shell")
	}
	return path, nil
}

// knownHostsFile answers the account's known_hosts, ~/.ssh/known_hosts in
// the home the adapter was given, walked as a file that is read: root's or
// this account's, and written by no one else. None is not ready, with the
// line that adds the host's key by hand, and never by the fetch.
func (g *Git) knownHostsFile(ctx context.Context, s subject) (string, error) {
	if g.cfg.Home == "" {
		return "", s.missing("cannot be found, since the adapter was given no home folder")
	}
	return g.walkFor(s, filepath.Join(g.cfg.Home, ".ssh", "known_hosts"))
}

// hostOf is the host of a URL parseURL holds, and its port, "" when it
// names none.
func hostOf(u string) (host, port string) {
	_, rest, _ := strings.Cut(u, "://")
	authority, _, _ := strings.Cut(rest, "/")
	if _, after, has := strings.Cut(authority, "@"); has {
		authority = after
	}
	host, port, _ = strings.Cut(authority, ":")
	return host, port
}

// hostKeyUnknown is whether err is git's exit with ssh's own line for a host
// key that known_hosts does not hold, or holds another key for. That exact
// line may decide which words the fetch's refusal says, and nothing else:
// the fetch has ended either way.
func hostKeyUnknown(err error) bool {
	ex, ok := errors.AsType[*gitrun.Exited](err)
	if !ok {
		return false
	}
	for line := range strings.SplitSeq(string(ex.Stderr), "\n") {
		if strings.TrimSuffix(line, "\r") == "Host key verification failed." {
			return true
		}
	}
	return false
}

// dumbHost says whether git ended on a host that serves only files, which a
// fetch with no history cannot be made from.
func dumbHost(err error) bool {
	ex, ok := errors.AsType[*gitrun.Exited](err)
	return ok && strings.Contains(string(ex.Stderr), "dumb http transport does not support shallow capabilities")
}

// cache makes the bare repository of the cache at repo, once. gitrun
// inits only in an empty folder: one an earlier init left half made is
// not ready, never read as the new repository's.
func (g *Git) cache(ctx context.Context, repo string, w work) error {
	if _, err := os.Lstat(filepath.Join(repo, "HEAD")); errors.Is(err, fs.ErrNotExist) {
		if _, err := g.run(ctx, repo, verbInit(), input{hooks: w.hooks}); err != nil {
			return g.answer("git init of the releases cache failed", err)
		}
	}
	return nil
}

// cacheResolve is the full object name of the commit ref, a tag's ref,
// names in repo, a bare repository of the cache. A ref that names none
// (rev-parse -q exits 1, saying nothing) is a *Missing.
func (g *Git) cacheResolve(ctx context.Context, repo string, ref value) (value, error) {
	out, err := g.run(ctx, repo, verbCacheResolve(), input{}, ref)
	if ex, ok := errors.AsType[*gitrun.Exited](err); ok && ex.Code == 1 && len(ex.Stderr) == 0 {
		return value{}, &Missing{Rev: ref.text}
	}
	if err != nil {
		return value{}, g.answer("git rev-parse of the fetched ref failed", err)
	}
	c, err := parseOIDLine(g.cfg.Say, out)
	if err != nil {
		return value{}, g.failed("git rev-parse printed what it does not print", err)
	}
	return c, nil
}

// cacheTree is the regular files, links and submodules of commit in repo,
// a bare repository of the cache, in git's order.
func (g *Git) cacheTree(ctx context.Context, repo string, commit value) ([]entry, error) {
	return g.cacheList(ctx, repo, commit, verbCacheTree(), parseTree)
}

// cacheList is the listing v prints of commit in repo, read by parse.
func (g *Git) cacheList(ctx context.Context, repo string, commit value, v verb, parse func(func(string) string, []byte) ([]entry, error)) ([]entry, error) {
	out, err := g.run(ctx, repo, v, input{}, commit)
	if err != nil {
		return nil, g.answer("git ls-tree of the releases cache failed", err)
	}
	files, err := parse(g.cfg.Say, out)
	if err != nil {
		return nil, g.failed("git ls-tree printed what it does not print", err)
	}
	return files, nil
}

// unpack has write fill a new folder, made at the path dir, beside
// folder, fresh by confine.MkdirFresh, in the private folder name of the
// cache, and moves it to folder
// with confine.RenameNoReplace, which never replaces. A folder
// the race made first is kept: fs.ErrExist is the fetch done. A system that
// cannot move without replacing (errors.ErrUnsupported) is passed on as it
// is, never tried again as a rename that may replace.
func (g *Git) unpack(cache *os.Root, name, folder string, write func(made *os.Root, dir string) error) (err error) {
	parent, err := mkdirShared(cache, name, confine.MkdirPrivate)
	if err != nil {
		return g.failed("the releases cache could not be made", err)
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	made, tmp, err := confine.MkdirFresh(parent, ".fetch-")
	if err != nil {
		return g.failed("the releases cache could not be written", err)
	}
	// after the rename there is no tmp, and removing it is no error
	defer func() { err = errors.Join(err, confine.RemoveAll(parent, tmp)) }()
	err = write(made, filepath.Join(filepath.Dir(folder), tmp))
	if err = errors.Join(err, made.Close()); err != nil {
		return err
	}
	if err := g.rename(parent, tmp, filepath.Base(folder)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return g.failed("the fetched files could not be put in the cache", err)
	}
	return nil
}

// mkdirShared is mkdir of the folder name in cache, a folder every run of one
// source, and every fill, writes into. Another run may find it as soon as it is
// made and put its own folder in it before the run that made it has looked, which
// mkdir refuses as confine.ErrNotEmpty. The folder is there then, so it is asked
// for once more and held to what every folder already there is held to. No other
// refusal is asked again, and this one not twice.
func mkdirShared(cache *os.Root, name string, mkdir func(*os.Root, string) (*os.Root, error)) (*os.Root, error) {
	made, err := mkdir(cache, name)
	if errors.Is(err, confine.ErrNotEmpty) {
		made, err = mkdir(cache, name)
	}
	if err != nil {
		return nil, fmt.Errorf("make %s: %w", name, err)
	}
	return made, nil
}

// rename moves from to to, both in root, with confine.RenameNoReplace, or
// through g.renaming when a test of this package set it.
func (g *Git) rename(root *os.Root, from, to string) error {
	if g.renaming != nil && testing.Testing() {
		return g.renaming(root, from, to)
	}
	if err := confine.RenameNoReplace(root, from, to); err != nil {
		return fmt.Errorf("rename %s: %w", from, err)
	}
	return nil
}

// freshFolder makes a folder of a new name in cache, and answers the name.
func freshFolder(cache *os.Root) (string, error) {
	made, name, err := confine.MkdirFresh(cache, ".tip-")
	if err != nil {
		return "", fmt.Errorf("make a folder of the releases cache: %w", err)
	}
	if err := made.Close(); err != nil {
		return "", fmt.Errorf("close folder %s: %w", name, err)
	}
	return name, nil
}

// removeTree takes away the folder name in cache, if it is there.
func removeTree(cache *os.Root, name string) error {
	if err := confine.RemoveAll(cache, name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	return nil
}

// openCache answers the releases cache dir as a root, made by privateRoot:
// a name the walk refuses is a *Refused in the cache's words, with the walk's
// observation and fix line; any other error is failed.
func (g *Git) openCache(dir string) (*os.Root, error) {
	cache, err := privateRoot(dir, g.cfg.Mounts)
	if u, ok := errors.AsType[*hosttrust.Unsafe](err); ok {
		return nil, releasesCache().refused("the releases cache "+dir+" is not trusted: "+u.Observed, u.Fix...)
	}
	if err != nil {
		return nil, g.failed("the releases cache could not be made", err)
	}
	return cache, nil
}

// privateRoot answers dir, the releases cache, as a root, once every name of
// it that is there is judged and what is missing is made (as the
// sandbox's make): host/trust's Private walks the nearest folder
// of dir that is there, dir itself when it is, as releasesCache's folder,
// top down, links followed, before anything is made or opened, so no folder
// and no repository is made through a link in a folder another account may
// write. Each folder that is missing is then made private, with no link
// followed in what is made. A folder that was there keeps its
// mode, as for the sandbox and host/fs's privateDirApart. The walk trusts
// mounts, the configured ones, as walkFor's does.
func privateRoot(dir string, mounts []string) (*os.Root, error) {
	s := releasesCache()
	root, err := hosttrust.Private(dir, hosttrust.Subject{Name: s.name, File: s.file, Last: s.last, Bare: true}, hosttrust.Who{Mounts: mounts})
	if err != nil {
		return nil, fmt.Errorf("make the releases cache: %w", err)
	}
	return root, nil
}

// private makes the folder name in root, private, by go-files'
// confine.MkdirPrivate: owner only whatever the umask, and on Windows an
// access list only this account and SYSTEM reach.
func private(root *os.Root, name string) error {
	made, err := confine.MkdirPrivate(root, name)
	if err != nil {
		return fmt.Errorf("make private folder %s: %w", name, err)
	}
	if err := made.Close(); err != nil {
		return fmt.Errorf("close folder %s: %w", name, err)
	}
	return nil
}

// writeAll writes data to out and closes it.
func writeAll(out *os.File, data []byte) (err error) {
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = out.Write(data)
	if err != nil {
		return fmt.Errorf("write data: %w", err)
	}
	return nil
}

// fetchInput is what fetch runs with in w: w's hooks folder; w's empty
// home where the verb is NoHome, so curl reads no .netrc; and the account's
// agent where the verb's transport is ssh and the run has one, and nowhere
// else. ssh is whether the transport is ssh.
func (g *Git) fetchInput(w work, fetch verb) (in input, ssh bool) {
	in = input{hooks: w.hooks}
	if fetch.v.NoHome {
		in.home = w.home
	}
	ssh = slices.Contains(fetch.v.Transports, "ssh")
	if ssh && g.cfg.Agent != "" {
		in.env = []string{"SSH_AUTH_SOCK=" + g.cfg.Agent}
	}
	return in, ssh
}

// work is a run's own folder of a write: hooks, an empty folder git
// takes as core.hooksPath, so no hook runs, home, an empty folder a verb
// with no home takes as its home, and index, the path of an index of the
// run's own.
type work struct {
	dir                string
	hooks, home, index value
	remove             func() error
}

// newWork makes a work folder in parent, fresh and private by go-files'
// confine.MkdirFresh, and its two empty folders in it private by
// confine.MkdirPrivate. With parent "" the folder is one of the account's own
// temp folder (hosttrust.FreshFolder), apart from every folder of apart, with
// mounts config's Mounts, which a later run takes away if this one is killed.
// With a parent the folder stays there, beside what is moved out of it, and
// mounts is not read.
func newWork(mounts []string, parent string, apart ...hosttrust.Apart) (_ work, err error) {
	dir, remove, err := workFolder(mounts, parent, apart)
	if err != nil {
		return work{}, fmt.Errorf("make the work folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return work{}, errors.Join(fmt.Errorf("open the work folder: %w", err), remove())
	}
	hooks, herr := parsePath(nil, filepath.Join(dir, "hooks"))
	home, merr := parsePath(nil, filepath.Join(dir, "home"))
	index, ierr := parsePath(nil, filepath.Join(dir, "index"))
	err = errors.Join(herr, merr, ierr)
	if err == nil {
		err = errors.Join(private(root, "hooks"), private(root, "home"))
	}
	if err = errors.Join(err, root.Close()); err != nil {
		return work{}, errors.Join(err, remove())
	}
	return work{dir: dir, hooks: hooks, home: home, index: index, remove: remove}, nil
}

// workFolder makes the folder of newWork and answers the call that removes it.
func workFolder(mounts []string, parent string, apart []hosttrust.Apart) (dir string, remove func() error, err error) {
	if parent == "" {
		dir, remove, err = hosttrust.FreshFolder(apart, mounts, ".gragas-")
		if err != nil {
			return "", nil, fmt.Errorf("trust fresh folder: %w", err)
		}
		return dir, remove, nil
	}
	top, err := os.OpenRoot(parent)
	if err != nil {
		return "", nil, fmt.Errorf("open the work folder's parent: %w", err)
	}
	root, name, err := confine.MkdirFresh(top, ".gragas-")
	if err == nil {
		err = root.Close()
	}
	if err = errors.Join(err, top.Close()); err != nil {
		return "", nil, err
	}
	dir = filepath.Join(parent, name)
	return dir, func() error { return removeAll(dir) }, nil
}

// removeAll removes dir and everything beneath it by go-files'
// confine.RemoveAll, in a root of the folder above, so a link met in it is
// removed as the link and never walked into. A dir that is not
// there is nil.
func removeAll(dir string) error {
	top, err := os.OpenRoot(filepath.Dir(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open the folder above %s: %w", dir, err)
	}
	return errors.Join(confine.RemoveAll(top, filepath.Base(dir)), top.Close())
}

// done removes the work folder of w, joining a failure to *err: a folder
// of the run's own left behind is a fault to say, though the write it
// served was made.
func (g *Git) done(w work, err *error) {
	if rerr := w.remove(); rerr != nil {
		*err = errors.Join(*err, g.failed("the work folder "+w.dir+" could not be removed", rerr))
	}
}

// runnerIn is runner with the folders of its runs in a work folder of this
// run's own, apart from every folder of apart, which the caller ends with
// done: gitrun removes each at its call's end, and a killed run leaves them
// where a later run takes them away. A temp folder that is refused is the
// *NotReady of tempRefused. what is the failure of a folder that could not be
// made for any other reason.
func (g *Git) runnerIn(ctx context.Context, what string, apart ...hosttrust.Apart) (*gitrun.Git, work, error) {
	r, err := g.runner(ctx)
	if err != nil {
		return nil, work{}, err
	}
	w, err := newWork(g.cfg.Mounts, "", apart...)
	if refused := tempRefused(err); refused != nil {
		return nil, work{}, refused
	}
	if err != nil {
		return nil, work{}, g.failed(what, err)
	}
	in, err := r.WorkIn(w.dir)
	if err == nil {
		return in, w, nil
	}
	if errors.Is(err, gitrun.ErrValue) && strings.ContainsRune(w.dir, filepath.ListSeparator) {
		err = separatorInTemp()
	} else {
		err = g.answer(what, err)
	}
	g.done(w, &err)
	return nil, work{}, err
}

// change is one named path of a commit: its line of index info, and
// whether it is a removal.
type change struct {
	path, mode string
	oid        value
	gone       bool
}

// Commit commits the named paths of root, the top of its repository, on
// HEAD, with message, and answers the new commit. Each path is checked on
// its parsed form; none enters an argv. Each file is read once, through a
// root no name leaves, and refused when any folder on its way or the file
// itself is a link or is no regular file; a path with no file is its
// removal. A path HEAD holds as a link or a submodule, or one below a folder
// HEAD holds as either, is refused, as nothing is committed over one.
// The commit is made by plumbing alone: the blobs are stored with
// no filter, the tree is HEAD's with the named paths set in an index of
// the run's own, so nothing else staged or changed is in it, and HEAD is
// moved only if it still names the parent. No hook runs. Then the
// repository's index is set for the named paths alone; a repository whose
// own configuration defines a filter is not ready (noFilter), and nothing is
// read or written. No path, a path named twice, a
// path whose content is HEAD's, or an empty message is an error and makes
// no commit.
func (g *Git) Commit(ctx context.Context, root model.Root, paths []string, message string) (_ string, err error) {
	dir, err := dirOf(root)
	if err != nil {
		return "", err
	}
	if err := checkMessage(message); err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New("a commit names at least one path")
	}
	for i, p := range paths {
		if err := checkPath(g.cfg.Say, p); err != nil {
			return "", err
		}
		if slices.Contains(paths[:i], p) {
			return "", fmt.Errorf("the path %q is named twice", p)
		}
	}
	if _, err := g.Who(ctx, root); err != nil {
		return "", err
	}
	if err := g.ready(ctx, dir); err != nil {
		return "", err
	}
	if err := g.atTop(ctx, dir); err != nil {
		return "", err
	}
	if err := g.noFilter(ctx, dir); err != nil {
		return "", err
	}
	headRev, err := parseRev("HEAD")
	if err != nil {
		return "", err
	}
	head, err := g.resolve(ctx, dir, headRev)
	if err != nil {
		return "", err
	}
	// before keeps HEAD's links: a file at a path HEAD holds as one is
	// refused by its mode, 120000
	before, err := g.tree(ctx, dir, headRev)
	if err != nil {
		return "", err
	}
	w, err := newWork(g.cfg.Mounts, "", hosttrust.WorkTree(dir))
	if refused := tempRefused(err); refused != nil {
		return "", refused
	}
	if err != nil {
		return "", g.failed("the commit's folder could not be made", err)
	}
	defer g.done(w, &err)
	changes, err := g.changes(ctx, dir, w, paths, before, len(head.text))
	if err != nil {
		return "", err
	}
	return g.commitOn(ctx, dir, w, head, changes, message)
}

// commitOn makes the commit of changes on head and moves HEAD to it.
func (g *Git) commitOn(ctx context.Context, dir string, w work, head value, changes []change, message string) (string, error) {
	info := indexInfo(changes, len(head.text))
	own := input{index: w.index, hooks: w.hooks}
	steps := []struct {
		v    verb
		what string
		in   input
		vals []value
	}{
		{verbReadTree(), "git read-tree failed", own, []value{head}},
		{verbIndexInfo(), "git update-index failed", input{index: w.index, hooks: w.hooks, stdin: info}, nil},
	}
	for _, s := range steps {
		if _, err := g.run(ctx, dir, s.v, s.in, s.vals...); err != nil {
			return "", g.answer(s.what, err)
		}
	}
	out, err := g.run(ctx, dir, verbWriteTree(), own)
	if err != nil {
		return "", g.answer("git write-tree failed", err)
	}
	tree, err := parseOIDLine(g.cfg.Say, out)
	if err != nil {
		return "", g.failed("git write-tree printed what it does not print", err)
	}
	msg := strings.TrimRight(message, "\n") + "\n"
	out, err = g.run(ctx, dir, verbCommitTree(), input{stdin: []byte(msg), hooks: w.hooks}, head, tree)
	if err != nil {
		return "", g.answer("git commit-tree failed", err)
	}
	commit, err := parseOIDLine(g.cfg.Say, out)
	if err != nil {
		return "", g.failed("git commit-tree printed what it does not print", err)
	}
	if _, err := g.run(ctx, dir, verbUpdateRef(), input{hooks: w.hooks}, commit, head); err != nil {
		return "", g.answer("git update-ref failed, so HEAD is as it was", err)
	}
	if _, err := g.run(ctx, dir, verbIndexReal(), input{stdin: info, hooks: w.hooks}); err != nil {
		return commit.text, g.failed("the commit "+commit.text+" is made, but the index could not be set to it for the named paths", err)
	}
	return commit.text, nil
}

// noFilter is nil when the repository's own configuration (local or worktree
// scope, include.path followed), as gitrun's Programs reads it, defines no
// filter: no filter.<driver>.clean, smudge or process. A commit's last step
// writes the repository's index, and gitrun has no index write that holds a
// filter off, so a commit refuses first. That write is asked of gitrun, and
// it lifts this refusal. A filter found is gitrun's *NotReady, FilterConfig, naming the key, and
// nothing is written. A filter of the account's or the system's runs as git
// runs it, as gitrun's Status holds. A setting written between this read
// and the commit is not held.
func (g *Git) noFilter(ctx context.Context, dir string) error {
	r, err := g.runner(ctx)
	if err != nil {
		return err
	}
	set, err := r.Programs(ctx, dir)
	if err != nil {
		return g.answer("git config could not be read", err)
	}
	for _, s := range set {
		if (s.Scope == "local" || s.Scope == "worktree") && filterKey(s.Key) {
			return notReadyOf(&gitrun.NotReady{Reason: gitrun.FilterConfig, Found: s.Key})
		}
	}
	return nil
}

// filterKey is whether key, as git prints it (section and name in lower
// case), is filter.<driver>.clean, smudge or process.
func filterKey(key string) bool {
	section, rest, ok := strings.Cut(key, ".")
	i := strings.LastIndexByte(rest, '.')
	if !ok || section != "filter" || i < 0 {
		return false
	}
	return slices.Contains([]string{"clean", "smudge", "process"}, rest[i+1:])
}

// atTop is nil when dir is the top of its repository: a named path is
// relative to it, as HEAD's tree is.
func (g *Git) atTop(ctx context.Context, dir string) error {
	out, err := g.run(ctx, dir, verbPrefix(), input{})
	if err != nil {
		return g.answer("git rev-parse --show-prefix failed", err)
	}
	if string(out) != "\n" {
		return fmt.Errorf("the root %s is not the top of its repository, so its paths are not the tree's", dir)
	}
	return nil
}

// changes reads each named path once and stores it as a blob, or notes its
// removal, and refuses a path whose content and mode are HEAD's. The mode
// of a file is go-gitrun's gitenv.CommitMode, git's own rule, of the entry
// read, the repository's core.fileMode and HEAD's mode for the path,
// which refuses a file at a path HEAD holds as a link or a
// submodule. No commit changes the kind of what HEAD holds: a path below
// what HEAD holds as a link, a submodule or a file is refused before it is
// read, and a file where HEAD holds a folder is
// refused once it is read. before is HEAD's files, links and submodules, in
// git's order, which parseTree holds it to.
func (g *Git) changes(ctx context.Context, dir string, w work, paths []string, before []entry, width int) (_ []change, err error) {
	fileMode, err := g.fileMode(ctx, dir, w)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, g.failed("the root could not be opened", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	out := make([]change, 0, len(paths))
	for _, p := range paths {
		c, err := g.changeOf(ctx, named{dir: dir, w: w, root: root, fileMode: fileMode, width: width}, before, p)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// named is what changes reads every path with: the repository's folder, the
// run's work, the root no name leaves, core.fileMode and the width of an
// object name.
type named struct {
	dir      string
	w        work
	root     *os.Root
	fileMode bool
	width    int
}

// changeOf is the one change of the named path p, as changes says.
func (g *Git) changeOf(ctx context.Context, n named, before []entry, p string) (change, error) {
	if err := underHeld(before, p); err != nil {
		return change{}, err
	}
	i, had := slices.BinarySearchFunc(before, p, byPath)
	data, info, err := g.readNamed(n.root, p)
	if err != nil {
		return change{}, err
	}
	if info == nil {
		// a link or a submodule HEAD holds and the tree does not is no
		// change, never its removal
		if !had || before[i].link || before[i].gitlink {
			return change{}, fmt.Errorf("commit %s: %w", p, errNoChange)
		}
		return change{path: p, gone: true}, nil
	}
	if err := overHeld(before, p); err != nil {
		return change{}, err
	}
	if err := foldedOnto(n.root, before, p); err != nil {
		return change{}, err
	}
	oid, err := g.hash(ctx, n.dir, n.w, data, n.width)
	if err != nil {
		return change{}, err
	}
	head := ""
	if had {
		head = before[i].fileMode()
	}
	// the mode is judged on info, the entry checked and found the same
	// file as the one opened, never by a second lookup of the name, which
	// would follow a link swapped in after the check
	mode, err := gitenv.CommitMode(info, n.fileMode, head)
	if err != nil {
		return change{}, fmt.Errorf("commit %s: %w", p, err)
	}
	if had && before[i].oid.text == oid.text && head == mode {
		return change{}, fmt.Errorf("commit %s: %w", p, errNoChange)
	}
	return change{path: p, mode: mode, oid: oid}, nil
}

// underHeld refuses p when a folder above it is one HEAD holds as a link
// (120000), a submodule (160000) or a file. git's index takes the new file
// in place of what HEAD holds there and drops that, unnamed: a commit of
// ld/y where HEAD's ld is a link replaces the link with a folder, one of
// sub/y puts a file of this repository where the submodule was,
// and one of f/y where HEAD's f is a file drops f.
// The check reads HEAD's tree listing, before, in git's
// order, and nothing on the disk.
func underHeld(before []entry, p string) error {
	for i := range len(p) {
		if p[i] != '/' {
			continue
		}
		j, ok := slices.BinarySearchFunc(before, p[:i], byPath)
		switch {
		case !ok:
		case before[j].link || before[j].gitlink:
			return fmt.Errorf("commit %s: HEAD holds %s as %s, and no file is committed over one or below it", p, p[:i], heldAs(before[j]))
		default:
			return fmt.Errorf("commit %s: HEAD holds %s as a file, %s, and no folder is committed where it stands: remove %s first, by its own name", p, p[:i], before[j].fileMode(), p[:i])
		}
	}
	return nil
}

// overHeld refuses a file at p where HEAD holds a folder, so where HEAD
// holds paths below p. git's index would drop each of them, unnamed, the
// links and submodules among them. The first one, in git's
// order, is named. Paths below p/ stand together in before, from where p/
// would be.
func overHeld(before []entry, p string) error {
	k, _ := slices.BinarySearchFunc(before, p+"/", byPath)
	if k < len(before) && strings.HasPrefix(before[k].path, p+"/") {
		return fmt.Errorf("commit %s: HEAD holds %s as a folder, with %s in it, and no file is committed where it stands: remove what it holds first, each by its own name", p, p, before[k].path)
	}
	return nil
}

// foldedOnto refuses p when a name on its way, a folder above it or its own,
// is spelled otherwise than a name HEAD holds in the same folder that this
// volume reads as the same file, as a disk that folds case reads LD and ld.
// git's index compares by bytes and would take both, so LD/y would commit
// beside HEAD's link ld, and the tree would then hold one folder under two
// spellings, one of them the link. Which names are one is the
// volume's and the folder's to say, so go-files' confine.Collide judges it,
// one name against one name in the folder that holds both. Each
// name of p is on the disk when it runs, as p was just read through each,
// so Collide makes no probe. A folder below one HEAD holds in no spelling
// is not read, as HEAD holds nothing in it.
func foldedOnto(root *os.Root, before []entry, p string) (err error) {
	parts := strings.Split(p, "/")
	dir := root
	defer func() {
		if dir != root {
			err = errors.Join(err, dir.Close())
		}
	}()
	for k, name := range parts {
		held := heldIn(before, strings.Join(parts[:k], "/"))
		if len(held) == 0 {
			return nil
		}
		if err := spelledApart(dir, p, parts[:k], name, held); err != nil {
			return err
		}
		if k == len(parts)-1 {
			return nil
		}
		below, err := openBelow(dir, name)
		if err != nil {
			return fmt.Errorf("commit %s: %w", p, err)
		}
		if dir != root {
			if err := dir.Close(); err != nil {
				return errors.Join(fmt.Errorf("commit %s: %w", p, err), below.Close())
			}
		}
		dir = below
	}
	return nil
}

// spelledApart refuses name, a name of p in the folder dir that the names
// above holds, when the folder reads it as one of held, HEAD's names there,
// spelled otherwise, naming HEAD's spelling.
func spelledApart(dir *os.Root, p string, above []string, name string, held []string) error {
	at := func(n string) string { return strings.Join(append(slices.Clip(above), n), "/") }
	for _, h := range held {
		if h == name {
			continue
		}
		same, err := confine.Collide(dir, name, h)
		if err != nil {
			return fmt.Errorf("commit %s: %w", p, err)
		}
		if same {
			return fmt.Errorf("commit %s: HEAD holds %s, a name this folder reads as %s, and no second spelling of one name is committed beside it: name it as HEAD spells it", p, at(h), at(name))
		}
	}
	return nil
}

// heldIn is the names HEAD holds in the folder under, "" for the top: the
// first part of each path below it, each once, in git's order.
func heldIn(before []entry, under string) []string {
	prefix := ""
	if under != "" {
		prefix = under + "/"
	}
	var names []string
	k, _ := slices.BinarySearchFunc(before, prefix, byPath)
	for _, e := range before[k:] {
		rest, ok := strings.CutPrefix(e.path, prefix)
		if !ok {
			break
		}
		name, _, _ := strings.Cut(rest, "/")
		if n := len(names); n == 0 || names[n-1] != name {
			names = append(names, name)
		}
	}
	return names
}

// openBelow opens the folder name in dir as a root of its own, refusing a
// link or no folder there, and one changed between the look and the open,
// as readNamed opens a file.
func openBelow(dir *os.Root, name string) (*os.Root, error) {
	seen, err := dir.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("look at %s: %w", name, err)
	}
	if !seen.IsDir() {
		return nil, fmt.Errorf("%s is a link or no folder, and no link is followed on a named path", name)
	}
	below, err := dir.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	opened, err := below.Stat(".")
	if err == nil && !os.SameFile(seen, opened) {
		err = fmt.Errorf("%s changed between the check and the open", name)
	}
	if err != nil {
		return nil, errors.Join(err, below.Close())
	}
	return below, nil
}

// byPath orders an entry against a path as git's listing does, by bytes.
func byPath(e entry, p string) int { return strings.Compare(e.path, p) }

// heldAs names what HEAD holds e as, with git's mode for it.
func heldAs(e entry) string {
	if e.gitlink {
		return "a submodule, 160000"
	}
	return "a link, 120000"
}

// hash stores data as a blob and answers its object id, which is width hex
// digits long, the repository's hash's.
func (g *Git) hash(ctx context.Context, dir string, w work, data []byte, width int) (value, error) {
	o, err := g.run(ctx, dir, verbHash(), input{stdin: data, hooks: w.hooks})
	if err != nil {
		return value{}, g.answer("git hash-object failed", err)
	}
	oid, err := parseOIDLine(g.cfg.Say, o)
	if err != nil || len(oid.text) != width {
		return value{}, g.failed("git hash-object printed what it does not print", errors.Join(err, fmt.Errorf("%q", clip(g.cfg.Say, o))))
	}
	return oid, nil
}

// fileMode is the repository's core.fileMode as git reads it: true or
// false, and true when it is not set, git's default, as git config exits 1
// and prints nothing. It runs with w's empty hooks folder: gitrun holds
// every verb run in a work tree's git dir to one.
func (g *Git) fileMode(ctx context.Context, dir string, w work) (bool, error) {
	out, err := g.run(ctx, dir, verbFileMode(), input{hooks: w.hooks})
	if ex, ok := errors.AsType[*gitrun.Exited](err); ok && ex.Code == 1 && len(ex.Stderr) == 0 {
		return true, nil
	}
	if err != nil {
		return false, g.answer("git config could not be read", err)
	}
	switch string(out) {
	case "true\n":
		return true, nil
	case "false\n":
		return false, nil
	}
	return false, g.failed("git config printed what it does not print", fmt.Errorf("%q", clip(g.cfg.Say, out)))
}

// readNamed reads the regular file at the slash path p in root, and answers
// its entry: each folder on the way and the file are read with Lstat, and a
// link or anything but a folder or a file refuses it; the file opened must
// be the one read. A path with nothing at it is no entry and no error.
func (g *Git) readNamed(root *os.Root, p string) (data []byte, _ fs.FileInfo, err error) {
	parts := strings.Split(p, "/")
	var info fs.FileInfo
	for i := range parts {
		name := filepath.Join(parts[:i+1]...)
		got, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("commit %s: %w", p, err)
		}
		switch last := i == len(parts)-1; {
		case !last && !got.IsDir():
			return nil, nil, fmt.Errorf("commit %s: %s is a link or no folder, and no link is followed on a named path", p, filepath.ToSlash(name))
		case last && !got.Mode().IsRegular():
			return nil, nil, fmt.Errorf("commit %s: it is a link or no regular file, and no link is followed on a named path", p)
		}
		info = got
	}
	if g.opening != nil && testing.Testing() {
		g.opening(filepath.FromSlash(p))
	}
	f, err := root.Open(filepath.FromSlash(p))
	if err != nil {
		return nil, nil, fmt.Errorf("commit %s: %w", p, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	opened, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("commit %s: %w", p, err)
	}
	if !os.SameFile(opened, info) {
		return nil, nil, fmt.Errorf("commit %s: it changed between the check and the open", p)
	}
	if info.Size() > maxListing {
		return nil, nil, fmt.Errorf("commit %s: %w: it is %d bytes", p, gitrun.ErrPastCap, info.Size())
	}
	data, err = io.ReadAll(io.LimitReader(f, maxListing+1))
	if err != nil {
		return nil, nil, fmt.Errorf("commit %s: %w", p, err)
	}
	return data, info, nil
}

// indexInfo is the index lines of changes, NUL-ended (update-index -z
// --index-info): mode, object and path; a removal is mode 0.
func indexInfo(changes []change, width int) []byte {
	var b strings.Builder
	for _, c := range changes {
		if c.gone {
			b.WriteString("0 " + strings.Repeat("0", width) + "\t" + c.path + "\x00")
			continue
		}
		b.WriteString(c.mode + " " + c.oid.text + "\t" + c.path + "\x00")
	}
	return []byte(b.String())
}

// checkMessage holds a commit's or a tag's message to one text of lines:
// UTF-8, not blank, and no control character but a newline or a tab.
func checkMessage(m string) error {
	if strings.TrimSpace(m) == "" || !utf8.ValidString(m) {
		return errors.New("a message is not empty and is UTF-8")
	}
	for _, r := range m {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("a message holds no control character, and this one holds %q", r)
		}
	}
	return nil
}

// TagFolder stores folder in the repository at root as one commit and the
// annotated tag name on it, each holding message. The tree is gitrun's
// TreeOf of folder, written through an index of its own in a work folder of
// this run's (runnerIn), kept apart from root and from folder, so root's
// index, work tree, HEAD and branches are as they were; the commit is
// CommitTreeAs's, on the commit HEAD names or on none when there is no
// commit yet, and moves no ref; the tag is MakeTag's, unsigned, its ref
// written only where there is none. Author, committer and tagger are the
// identity the repository commits as, read first, so with none set nothing
// is written and the error names what is missing. A tag of that name
// already there is refused before anything is written, and one made
// meanwhile is refused by MakeTag, matching fs.ErrExist; it is not moved.
// No hook runs: each write is gitrun's, with an empty hooks folder.
func (g *Git) TagFolder(ctx context.Context, root model.Root, folder, name, message string) (model.FolderTag, error) {
	dir, err := dirOf(root)
	if err != nil {
		return model.FolderTag{}, err
	}
	src := filepath.FromSlash(folder)
	if !filepath.IsAbs(src) || filepath.Clean(src) != src {
		return model.FolderTag{}, fmt.Errorf("the folder %q is not an absolute, clean path", folder)
	}
	t, err := parseTag(name)
	if err != nil {
		return model.FolderTag{}, err
	}
	if err := checkMessage(message); err != nil {
		return model.FolderTag{}, err
	}
	if _, err := g.Who(ctx, root); err != nil {
		return model.FolderTag{}, err
	}
	if err := g.ready(ctx, dir); err != nil {
		return model.FolderTag{}, err
	}
	tags, err := g.Tags(ctx, root)
	if err != nil {
		return model.FolderTag{}, err
	}
	if slices.ContainsFunc(tags, func(m model.Tag) bool { return m.Name == t.text }) {
		return model.FolderTag{}, tagThere(t.text)
	}
	headRev, err := parseRev("HEAD")
	if err != nil {
		return model.FolderTag{}, err
	}
	parent := ""
	head, err := g.resolve(ctx, dir, headRev)
	var missing *Missing
	switch {
	case errors.As(err, &missing):
	case err != nil:
		return model.FolderTag{}, err
	default:
		parent = head.text
	}
	r, err := g.runner(ctx)
	if err != nil {
		return model.FolderTag{}, err
	}
	tree, err := g.treeOf(ctx, dir, src)
	if err != nil {
		return model.FolderTag{}, err
	}
	commit, err := r.CommitTreeAs(ctx, dir, tree, parent, message, gitrun.Identity{})
	if err != nil {
		return model.FolderTag{}, g.answer("git commit-tree failed, so no tag is made", err)
	}
	obj, err := r.MakeTag(ctx, dir, t.text, commit, message, gitrun.Identity{})
	if errors.Is(err, fs.ErrExist) {
		return model.FolderTag{}, tagThere(t.text)
	}
	if err != nil {
		return model.FolderTag{}, g.answer("the tag could not be made", err)
	}
	return model.FolderTag{Tag: t.text, Object: obj, Commit: commit, Tree: tree, Parent: parent}, nil
}

// treeOf is the tree of folder, written into the repository at dir. gitrun
// copies every file of folder first, into the work folder of runnerIn, which
// is gone, or its failure said, before a commit or a tag is made.
func (g *Git) treeOf(ctx context.Context, dir, folder string) (tree string, err error) {
	r, w, err := g.runnerIn(ctx, "the folder the tree is written in could not be made", hosttrust.WorkTree(dir), hosttrust.Apart{Name: "the release folder", Dir: folder})
	if err != nil {
		return "", err
	}
	defer g.done(w, &err)
	tree, err = r.TreeOf(ctx, dir, folder)
	if err != nil {
		return "", g.answer("the folder's tree could not be written", err)
	}
	return tree, nil
}

// tagThere is the refusal of a tag already there: it matches fs.ErrExist,
// and the tag is left as it is.
func tagThere(name string) error {
	return fmt.Errorf("the tag %s is already there, and is left as it is: %w", name, fs.ErrExist)
}

// copyFolder replaces the folder of the cache named by name, below the
// cache's own folder, with a copy of the folder at from that follows no link.
// It is here because confine is imported by this file alone.
func (g *Git) copyFolder(cache *os.Root, name, folder string, from *os.Root) error {
	there := filepath.Join(name, filepath.Base(folder))
	// only a folder that is there was opened, and is about to go
	if _, err := cache.Lstat(there); err == nil {
		if err := g.letGo(folder); err != nil {
			return err
		}
	}
	if err := confine.RemoveAll(cache, there); err != nil {
		return g.failed("the releases cache could not be written", err)
	}
	return g.unpack(cache, name, folder, func(made *os.Root, _ string) error { return confine.CopyTree(made, from) })
}
