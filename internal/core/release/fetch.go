// Package release is the release context (architecture 4.3, 7.1): it fetches
// a rulebook's release at a tag and holds it to the content hash the
// maintainer gave (S67 at init, S69 for an import added later), to its
// digest list, and to the withdrawn list. Nothing in a release is signed,
// and this package writes no hash: the maintainer gives it, and the release
// either has it or is refused (release-pin-by-hash). Only the digest list
// decides what a fetched release holds; a release's own bundle, changelog
// and health are display only here.
package release

import (
	"context"
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/tally"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TreeHash starts a content hash, a release's fingerprint: the tree's sum as
// Remote.Sum gives it, t2: and 64 lowercase hex digits. It is the one form
// there is.
const TreeHash = "t2:"

// Want is the release to fetch and the fingerprint it must have.
type Want struct {
	// Source is where the release is fetched from, as identity or the pin
	// names it. Decides: the repository the tag is read from.
	Source string
	// Version is the release, major.minor.patch. Decides: the tag is "v"
	// and the version.
	Version string
	// ContentHash is the fingerprint the maintainer gave, "t2:" and 64
	// lowercase hex digits, or "" when none was given. Decides: the release is
	// used only when its tree has it. With none, the tag's message must state
	// the fingerprint, and the tree must have that.
	ContentHash string
	// Say is laid on the source and the version before a message cuts them,
	// and hides what the names list holds; nil says them as they are.
	Say func(word string) string
	// Field is where the hash was read, as a person finds it: the file and
	// key, such as "--content-hash". Display only.
	Field string
	// NeedHash says the caller must give the hash: a parent or an import is
	// never used on its tag's word alone (S64, S67, S69). Without it, an
	// empty ContentHash is read from the tag's message.
	NeedHash bool
	// Name is the rulebook's name, "" when the caller has none to give. When
	// given, the tag's message must name it: a tag of another rulebook is
	// refused.
	Name string
	// Commit is the commit the lock holds the tag at, "" when there is no
	// lock. Decides nothing: a tag that now names another commit is a warning
	// (Fetched.Moved), since the fingerprint is what holds the release.
	Commit string
	// Sum is the walk this run already made of the release's folder, the zero
	// value for none, and the folder is then walked. Decides, for the folder it
	// was made of and no other: its fingerprint and digests are taken, and the
	// folder is not walked again.
	Sum model.TreeSum
}

// Moved is a tag that names another commit than the lock holds it at.
type Moved struct {
	// Locked is the commit the lock holds the tag at.
	Locked string
	// Now is the commit the tag names now.
	Now string
}

// Fetched is a release whose tree has the fingerprint wanted, every file of
// it listed with its digest.
type Fetched struct {
	// Root is the release's folder in the releases cache, opened.
	Root model.Root
	// Hash is the fingerprint its tree has, which the tag's message or the
	// content hash gave.
	Hash string
	// Commit is the commit the tag names, which the lock keeps, or Want.Commit
	// where Filled is set and no tag was asked for.
	Commit string
	// Moved is set when the lock held the tag at another commit. It warns;
	// it never refuses the release by itself.
	Moved *Moved
	// Tag is what the reading the hash was held with said of the tag (TagStates).
	Tag model.TagInfo
	// List is its digest list.
	List List
	// Fresh is true when the release was fetched now, and false when the
	// copy already in the cache was held to the hash and kept.
	Fresh bool
	// Filled is true for a copy made from an installed package. Where the
	// source was asked for its tag, Tag is what it said and Commit is the
	// tag's; where it was not, Tag says nothing and Commit is Want.Commit.
	Filled bool
	// WithdrawnChecked is false when no withdrawn list was given, so this
	// fetch says nothing of a withdrawal.
	WithdrawnChecked bool
	// Withdrawn is the withdrawal of this release, when the list names it.
	// It warns; it never refuses the release by itself (S11).
	Withdrawn *Withdrawal
	// Archived is the rulebook's archive, when the list says it is archived.
	// It warns.
	Archived *Archived
}

// Fetch fetches the release want names into the releases cache, the folder
// cache, and answers it once it has the hash want gives. A copy the cache
// already holds is held to the same checks first, and kept when it passes;
// one that fails is removed and fetched again, once. In order, each failure
// a *Refused naming its cause, a release never used once one is found:
//
//   - the hash given is in no form read (HashForm), before anything is
//     fetched;
//   - the folder fetched is not below cache (Outside);
//   - the tree holds a release/ folder (Legacy);
//   - the tag's message is no release's (TagMessageBad), or the tag is
//     lightweight and no hash was given (TagNotAnnotated), or the message has
//     no fingerprint line and no hash was given (HashEmpty);
//   - the tree's fingerprint, Remote.SumFiles of it, is not the one the message
//     states or the hash given (HashMismatch);
//   - an entry of the tree is no plain file (FileNotPlain);
//   - the tree's files are not the ones its fingerprint was made from
//     (FileChanged);
//   - the tree, held to those hashes, has no rulebook.json (FileMissing).
//
// The fingerprint is always computed from the tree fetched. Each file of it
// is listed in the answer by the digest that walk gave it, since no list is
// read from the release. A release written to a contract this engine does not
// read ends *NotReady naming both versions, and so does a run with no git. withdrawn
// is the bytes of the rulebook's withdrawn list, read before anything is
// fetched; nil says no list was fetched, and the answer says so. A refused
// copy is removed from the cache, but for one Want.keeps; a removal that
// fails is joined to the refusal.
func Fetch(ctx context.Context, rd port.Readers, tree port.Tree, cache string, want Want, withdrawn []byte) (Fetched, error) {
	defer tally.Start("release", "fetch and verify")()
	medium, remote := rd.Medium, rd.Remote
	if err := WantForm(want); err != nil {
		return Fetched{}, err
	}
	var list *Withdrawn
	if withdrawn != nil {
		w, err := ParseWithdrawn(withdrawn)
		if err != nil {
			return Fetched{}, err
		}
		list = &w
	}
	held, err := medium.Held(ctx, want.Source, want.Version)
	fresh := false
	if errors.Is(err, port.ErrNotFetched) {
		held, err = medium.Release(ctx, want.Source, want.Version)
		fresh = true
	}
	if err != nil {
		if fresh {
			return Fetched{}, unready(err, want)
		}
		// Held answers from the cache and never reaches a URL; a source that is
		// a path it could not look at is marked so, and InCache leaves it
		return Fetched{}, InCache(unready(err, want))
	}
	root := held.Root
	out, err := verify(ctx, remote, tree, cache, held, want)
	var r *Refused
	if !fresh && errors.As(err, &r) && !want.keeps(r) {
		if derr := remote.Discard(ctx, root); derr != nil {
			return Fetched{}, errors.Join(err, derr)
		}
		held, err = medium.Release(ctx, want.Source, want.Version)
		if err != nil {
			return Fetched{}, unready(err, want)
		}
		fresh = true
		root = held.Root
		out, err = verify(ctx, remote, tree, cache, held, want)
	}
	if errors.As(err, &r) && !want.keeps(r) {
		return Fetched{}, errors.Join(err, remote.Discard(ctx, root))
	}
	if err != nil {
		// the checks read the copy the cache holds, fetched now or before
		return Fetched{}, InCache(err)
	}
	out.Fresh = fresh
	warn(&out, list, want.Version)
	return out, nil
}

// keeps reports whether the copy r refuses stays where it is: one that is not
// below the cache, which is not this engine's to remove, and one that has the
// content hash the caller gave and no bundle or rulebook table. That one is the tree meant, so
// fetching it again gives the same tree, and every read of it is refused.
func (w Want) keeps(r *Refused) bool {
	return r.Cause == Outside || r.Cause == FileMissing && w.ContentHash != ""
}

// warn sets what the withdrawn list says of version on out: that the list
// was read, the release's withdrawal if it has one, and the archive. The
// list warns and never refuses (S11); nil says no list was fetched.
func warn(out *Fetched, list *Withdrawn, version string) {
	if list == nil {
		return
	}
	out.WithdrawnChecked = true
	out.Archived = list.Archived
	for i := range list.Entries {
		if list.Entries[i].Release == version {
			out.Withdrawn = &list.Entries[i]
		}
	}
}

// cutSaid is word as a message of this want names it: said first, then cut.
func (w Want) cutSaid(word string) string {
	if w.Say != nil {
		word = w.Say(word)
	}
	return clip(word)
}

// WantForm refuses a hash that is empty or in no form this engine reads,
// before anything is fetched. Fetch asks it first; Held asks it once the
// cache holds the release, so a command that only plans asks it itself.
func WantForm(want Want) error {
	field := want.Field
	if field == "" {
		field = "the content hash"
	}
	if want.Source == "" || !semverRE.MatchString(want.Version) {
		return fmt.Errorf("%s: a release is fetched by its source and a version major.minor.patch, and %q of %q is not one", field, want.cutSaid(want.Version), want.cutSaid(want.Source))
	}
	h := want.ContentHash
	if h == "" {
		if want.NeedHash {
			return refuse(HashEmpty, "%s is empty: the maintainer gives the content hash of release %s of %s (S67 at init, S69 for an import added later), and no release is fetched or used without it", field, want.Version, cut(want.Source))
		}
		// the tag's message states it, or the release is refused once fetched
		return nil
	}
	if rest, ok := strings.CutPrefix(h, TreeHash); ok && isHex64(rest) {
		return nil
	}
	return refuse(HashForm, "%s is %q, which is no content hash: it is the release's fingerprint, %q and 64 lowercase hex digits", field, cut(h), TreeHash)
}

// unready is a Remote failure: no git is not ready, with both ways to name
// one, and anything else is said as it is, with the release named.
func unready(err error, want Want) error {
	if errors.Is(err, port.ErrUnavailable) {
		return &NotReady{What: "git", Msg: "release " + want.Version + " of " + want.cutSaid(want.Source) + " is fetched by git, and this run has none. Set programs.git in the settings file, or the variable GRAGAS_GIT, to git's absolute path (docs/settings.md): not ready", Err: err}
	}
	return fmt.Errorf("fetch release %s of %s: %w", want.Version, want.cutSaid(want.Source), model.FetchLateNext(err))
}

// verify holds the folder root to every check Fetch names, in order. A filled
// copy was found by its fingerprint and not by a tag, so it needs want's.
func verify(ctx context.Context, remote port.Remote, tree port.Tree, cache string, held model.Placed, want Want) (Fetched, error) {
	root, info := held.Root, held.Info
	if held.Filled {
		want.NeedHash = true
		if err := WantForm(want); err != nil {
			return Fetched{}, err
		}
	}
	book, err := confine(tree, cache, root)
	if err != nil {
		return Fetched{}, err
	}
	if err := noLegacy(tree, book); err != nil {
		return Fetched{}, err
	}
	stated, err := statedBy(info, want)
	if err != nil {
		return Fetched{}, err
	}
	sum, err := sumOf(ctx, remote, root, want.Sum)
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	got := sum.Fingerprint
	for _, expected := range []struct {
		by, hash string
		given    bool
	}{{"the tag's message", stated, false}, {fieldOf(want), want.ContentHash, true}} {
		if expected.hash != "" && got != expected.hash {
			r := refuse(HashMismatch, "%s gives %s, and release %s of %s has %s: it is not the release that was meant, and it is not used", expected.by, expected.hash, want.Version, cut(want.Source), got)
			r.Given = expected.given
			return Fetched{}, r
		}
	}
	list, err := listTree(tree, book, sum.Files)
	if err != nil {
		return Fetched{}, err
	}
	out := Fetched{Root: book, Hash: got, List: list, Commit: info.Commit, Tag: info, Filled: held.Filled}
	if held.Filled && info == (model.TagInfo{}) {
		// no tag was looked at, so none has moved, and the lock's word stands
		out.Commit = want.Commit
		return out, nil
	}
	if want.Commit != "" && want.Commit != info.Commit {
		out.Moved = &Moved{Locked: want.Commit, Now: info.Commit}
	}
	return out, nil
}

// sumOf is the walk of the folder root: walked, when this run made it of that
// folder, and else one made here, so each file is held to the digest the
// fingerprint was made from, whoever walked.
func sumOf(ctx context.Context, remote port.Remote, root model.Root, walked model.TreeSum) (model.TreeSum, error) {
	if walked.Root == root && walked.Fingerprint != "" {
		return walked, nil
	}
	return remote.SumFiles(ctx, root)
}

// statedBy is the fingerprint the tag's message states, "" when none is
// needed because the maintainer's hash holds the release instead. A tag that
// states none, lightweight or with no fingerprint line, is refused unless
// want gives a content hash. A folder source states none and needs none.
func statedBy(info model.TagInfo, want Want) (string, error) {
	if info.Folder {
		// a folder states no fingerprint: the one computed is shown for a yes,
		// or held to the hash the maintainer gave
		return "", nil
	}
	field := fieldOf(want)
	if !info.Annotated {
		if want.ContentHash != "" {
			return "", nil
		}
		return "", notStated(TagNotAnnotated, "release %s of %s is a lightweight tag, which states no fingerprint, and %s is empty", want.Version, cut(want.Source), field)
	}
	msg, err := ParseTagMessage(info.Message)
	if err != nil {
		// the hash stands in for a tag that states nothing, never for one
		// TagStates refuses, which fetch would refuse too: a fingerprint line
		// under another first line is a bad message, not a source's tag
		if _, bad := TagStates(info, want.Name, want.Version); bad != nil {
			return "", bad
		}
		if want.ContentHash != "" {
			return "", nil
		}
		return "", err
	}
	if want.Name != "" && msg.Rulebook != want.Name {
		return "", refuse(TagMessageBad, "the tag v%s of %s says it is a release of %q, and the release wanted is of %q", want.Version, cut(want.Source), cut(msg.Rulebook), cut(want.Name))
	}
	if msg.Version != want.Version {
		return "", refuse(TagMessageBad, "the tag v%s of %s says it is release %s", want.Version, cut(want.Source), msg.Version)
	}
	if msg.Fingerprint == "" {
		// a "fingerprint:" line that parsed as none is no silence either
		if _, bad := TagStates(info, msg.Rulebook, want.Version); bad != nil {
			return "", bad
		}
	}
	if msg.Fingerprint == "" && want.ContentHash == "" {
		return "", notStated(HashEmpty, "the tag v%s of %s states no \"fingerprint: \" line, and %s is empty", want.Version, cut(want.Source), field)
	}
	return msg.Fingerprint, nil
}

// noLegacy refuses a tree that holds a release entry, a file or folder named release, the layout of the
// releases before this one: nothing reads it, and no fallback does.
func noLegacy(tree port.Tree, book model.Root) error {
	switch _, err := tree.Stat(book, "release"); {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("stat release/ of the release: %w", err)
	}
	return refuse(Legacy, "the release holds a release entry (a file or folder named release), the layout of releases before this one, which this engine does not read: it is not used")
}

// listTree lists every file of the tree at book with its digest, in byte
// order of path, as the release holds them: each must be a plain file, by any
// of its names since a store may hard-link what it holds, within
// the bound a release file is read to, and the tree no more than MaxEntries
// of them. The contract is the bundle's own; a major newer than this
// engine's ends not ready. With walked, the digests of the walk that gave the
// tree its fingerprint, a file's digest is the walk's and the file is not
// read, but for the bundle and the rulebook table, whose bytes are held to it,
// those of the one Form names being kept; a file the
// walk did not list came after it, and is refused, and so is a tree that no
// longer holds a file the walk listed. A file in .git, which no fingerprint
// covers, is read as without a walk.
func listTree(tree port.Tree, book model.Root, walked map[string]string) (List, error) {
	entries, err := tree.List(book, "", model.Every)
	if err != nil {
		return List{}, fmt.Errorf("list the release's files: %w", err)
	}
	out := List{}
	// the bytes of the file a release is read by
	heads := map[string][]byte{}
	for _, e := range entries {
		switch {
		case e.Special || e.Link:
			return List{}, refuse(FileNotPlain, "the release's %s is no plain file or folder (a link, a pipe or a device), and is not read", cut(e.Path))
		case e.Dir:
			continue
		case e.Size > MaxFile:
			return List{}, refuse(FileNotPlain, "the release's %s holds %d bytes, over the %d a release file may, and is not read", cut(e.Path), e.Size, MaxFile)
		case len(out.Files) >= MaxEntries:
			return List{}, refuse(FileNotPlain, "the release holds more than the %d files a release may", MaxEntries)
		}
		if err := listFile(tree, book, e.Path, walked, &out, heads); err != nil {
			return List{}, err
		}
	}
	slices.SortFunc(out.Files, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	// held to the walk before anything is parsed: bytes that differ from it
	// are never read as a contract
	if walked != nil {
		if at := Unlike(walked, out.Files); at != "" {
			_, was := walked[at]
			return List{}, SinceWalk(at, was, slices.ContainsFunc(out.Files, func(f Entry) bool { return f.Path == at }))
		}
	}
	at := Form(out)
	if at == "" {
		return List{}, noTable()
	}
	line, err := rulebookOf(heads[at])
	if err != nil {
		return List{}, err
	}
	out.Contract, out.MinEngine = line.contract, line.minEngine
	if _, listed := walked[at]; listed {
		out.FormBytes = heads[at]
	}
	return out, contractReads(out.Contract, out.MinEngine)
}

// listFile adds the file at of the tree at book to out, as listTree says, and
// puts its bytes in heads when it is a file a release is read by.
func listFile(tree port.Tree, book model.Root, at string, walked map[string]string, out *List, heads map[string][]byte) error {
	sum, listed := walked[at]
	head := at == RulebookTable
	if listed && !head {
		out.Files = append(out.Files, Entry{Path: at, Digest: sum})
		return nil
	}
	// the release is loaded from these bytes, and a file it is loaded from is
	// a file by its one name
	names := port.AnyName
	if head {
		names = port.SoleName
	}
	data, err := tree.ReadWithin(book, at, MaxFile, names)
	if errors.Is(err, port.ErrManyNames) {
		return refuse(FileNotPlain, "the release's %s has more than one name, and a table a release is loaded from has one", at)
	}
	if err != nil {
		return readFault(at, err, FileNotPlain)
	}
	got := digest.Hex(data)
	if walked != nil && got != sum && !unsummed(at) {
		return SinceWalk(at, listed, true)
	}
	out.Files = append(out.Files, Entry{Path: at, Digest: got})
	if head {
		heads[at] = data
	}
	return nil
}

// SinceWalk refuses the release's file at, which is not as the walk that gave
// the release its fingerprint found it: walked says the walk had it, and there
// that it is there now.
func SinceWalk(at string, walked, there bool) *Refused {
	switch {
	case !walked:
		return refuse(FileChanged, "%s was put in the release after it was held to its fingerprint, and it is not read", cut(at))
	case !there:
		return refuse(FileChanged, "%s is gone since the release was held to its fingerprint, and the release is not read", cut(at))
	default:
		return refuse(FileChanged, "%s changed after the release was held to its fingerprint, and it is not read", cut(at))
	}
}

// unsummed says whether at, a path from the folder walked, is one no
// fingerprint covers: .git and what is beneath it.
func unsummed(at string) bool { return at == ".git" || strings.HasPrefix(at, ".git/") }

// Unlike is the first path, in byte order, that files and the walk of their
// folder do not both hold with one digest, "" when they hold the same: walked
// is the walk's model.TreeSum.Files, and a file in .git, which no fingerprint
// covers, is not compared. With "" the fingerprint is the one of these files.
func Unlike(walked map[string]string, files []Entry) string {
	first, listed := "", make(map[string]bool, len(files))
	unlike := func(at string) {
		if first == "" || at < first {
			first = at
		}
	}
	for _, f := range files {
		listed[f.Path] = true
		if sum, ok := walked[f.Path]; (!ok || sum != f.Digest) && !unsummed(f.Path) {
			unlike(f.Path)
		}
	}
	for at := range walked {
		if !listed[at] {
			unlike(at)
		}
	}
	return first
}

// contractReads ends not ready on a contract of any other major than this
// engine's: it reads its own alone. The error carries minEngine, the oldest
// gragas the release asks for.
func contractReads(contract, minEngine string) error {
	theirs, _, _ := strings.Cut(contract, ".")
	mine, _, _ := strings.Cut(model.ContractVersion, ".")
	t, err := strconv.Atoi(theirs)
	if err != nil {
		return refuse(FileNotPlain, "contract %s has no whole major", word(contract))
	}
	m, err := strconv.Atoi(mine)
	if err != nil {
		return fmt.Errorf("this engine's contract %q has no whole major: %w", model.ContractVersion, err)
	}
	if t != m {
		return &NotReady{What: "contract", Theirs: contract, Ours: model.ContractVersion, MinEngine: minEngine,
			Msg: "the release is written to contract " + contract + ", another major than this engine reads (contract " + model.ContractVersion + "): not ready"}
	}
	return nil
}

func fieldOf(want Want) string {
	if want.Field == "" {
		return "the content hash"
	}
	return want.Field
}

// confine opens root once it lies below the releases cache, through no
// link: a folder the Remote answered anywhere else is refused, and never
// removed, since it is not the cache's to remove.
func confine(tree port.Tree, cache string, root model.Root) (model.Root, error) {
	if cache == "" {
		return "", errors.New("no releases cache was named, so no fetched release can be held to it")
	}
	in, err := tree.Open(cache)
	if err != nil {
		return "", fmt.Errorf("open the releases cache: %w", err)
	}
	rel, err := tree.Within(in, string(root))
	if err != nil || rel == "" || rel == "." {
		return "", refuse(Outside, "the release was fetched to %s, which is not a folder below the releases cache %s, and it is not read", root, cache)
	}
	book, err := tree.Open(string(root))
	if err != nil {
		return "", fmt.Errorf("open the fetched release at %s: %w", root, err)
	}
	return book, nil
}

// readFault turns an error reading the file at p into a refusal: missing, or
// reached through a link; anything else is an adapter's failure, said as it is.
func readFault(p string, err error, missing Cause) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(missing, "the release holds no %s, which its digest list names", p)
	case errors.Is(err, port.ErrOutside), errors.Is(err, port.ErrLinked):
		return refuse(FileNotPlain, "the release's %s is reached through a link, and is not read", p)
	}
	return fmt.Errorf("read %s of the release: %w", p, err)
}
