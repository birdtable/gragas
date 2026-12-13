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
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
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
	// Commit is the commit the tag names, which the lock keeps.
	Commit string
	// Moved is set when the lock held the tag at another commit. It warns;
	// it never refuses the release by itself.
	Moved *Moved
	// List is its digest list.
	List List
	// Fresh is true when the release was fetched now, and false when the
	// copy already in the cache was held to the hash and kept.
	Fresh bool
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
//   - the tree's fingerprint, Remote.Sum of it, is not the one the message
//     states or the hash given (HashMismatch);
//   - an entry of the tree is no plain file (FileNotPlain).
//
// The fingerprint is always computed from the tree fetched. Each file of it
// is listed by its digest in the answer, computed here, since no list is
// read from the release. A release written to a contract this engine does not
// read ends *NotReady naming both versions, and so does a run with no git. withdrawn
// is the bytes of the rulebook's withdrawn list, read before anything is
// fetched; nil says no list was fetched, and the answer says so. A refused
// copy is removed from the cache; a removal that fails is joined to the
// refusal.
func Fetch(ctx context.Context, remote port.Remote, tree port.Tree, cache string, want Want, withdrawn []byte) (Fetched, error) {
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
	tag := "v" + want.Version
	root, err := remote.Fetched(ctx, want.Source, tag)
	fresh := false
	if errors.Is(err, port.ErrNotFetched) {
		root, err = remote.Fetch(ctx, want.Source, tag)
		fresh = true
	}
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	out, err := verify(ctx, remote, tree, cache, root, want)
	var r *Refused
	if !fresh && errors.As(err, &r) && r.Cause != Outside {
		if derr := remote.Discard(ctx, root); derr != nil {
			return Fetched{}, errors.Join(err, derr)
		}
		root, err = remote.Fetch(ctx, want.Source, tag)
		if err != nil {
			return Fetched{}, unready(err, want)
		}
		fresh = true
		out, err = verify(ctx, remote, tree, cache, root, want)
	}
	if errors.As(err, &r) && r.Cause != Outside {
		return Fetched{}, errors.Join(err, remote.Discard(ctx, root))
	}
	if err != nil {
		return Fetched{}, err
	}
	out.Fresh = fresh
	warn(&out, list, want.Version)
	return out, nil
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

// WantForm refuses a hash that is empty or in no form this engine reads,
// before anything is fetched. Fetch asks it first; Held asks it once the
// cache holds the release, so a command that only plans asks it itself.
func WantForm(want Want) error {
	field := want.Field
	if field == "" {
		field = "the content hash"
	}
	if want.Source == "" || !semverRE.MatchString(want.Version) {
		return fmt.Errorf("%s: a release is fetched by its source and a version major.minor.patch, and %q of %q is not one", field, clip(want.Version), clip(want.Source))
	}
	h := want.ContentHash
	if h == "" {
		if want.NeedHash {
			return refuse(HashEmpty, "%s is empty: the maintainer gives the content hash of release %s of %s (S67 at init, S69 for an import added later), and no release is fetched or used without it", field, want.Version, clip(want.Source))
		}
		// the tag's message states it, or the release is refused once fetched
		return nil
	}
	if rest, ok := strings.CutPrefix(h, TreeHash); ok && isHex64(rest) {
		return nil
	}
	return refuse(HashForm, "%s is %q, which is no content hash: it is the release's fingerprint, %q and 64 lowercase hex digits", field, clip(h), TreeHash)
}

// unready is a Remote failure: no git is not ready, and anything else is
// said as it is, with the release named.
func unready(err error, want Want) error {
	if errors.Is(err, port.ErrUnavailable) {
		return &NotReady{What: "git", Msg: "release " + want.Version + " of " + clip(want.Source) + " is fetched by git, and this run has none: not ready", Err: err}
	}
	return fmt.Errorf("fetch release %s of %s: %w", want.Version, clip(want.Source), err)
}

// verify holds the folder root to every check Fetch names, in order.
func verify(ctx context.Context, remote port.Remote, tree port.Tree, cache string, root model.Root, want Want) (Fetched, error) {
	book, err := confine(tree, cache, root)
	if err != nil {
		return Fetched{}, err
	}
	if err := noLegacy(tree, book); err != nil {
		return Fetched{}, err
	}
	info, err := remote.TagInfo(ctx, want.Source, "v"+want.Version)
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	stated, err := statedBy(info, want)
	if err != nil {
		return Fetched{}, err
	}
	got, err := remote.Sum(ctx, root)
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	for _, expected := range []struct{ by, hash string }{{"the tag's message", stated}, {fieldOf(want), want.ContentHash}} {
		if expected.hash != "" && got != expected.hash {
			return Fetched{}, refuse(HashMismatch, "%s gives %s, and release %s of %s has %s: it is not the release that was meant, and it is not used", expected.by, expected.hash, want.Version, clip(want.Source), got)
		}
	}
	list, err := listTree(tree, book)
	if err != nil {
		return Fetched{}, err
	}
	out := Fetched{Root: book, Hash: got, List: list, Commit: info.Commit}
	if want.Commit != "" && want.Commit != info.Commit {
		out.Moved = &Moved{Locked: want.Commit, Now: info.Commit}
	}
	return out, nil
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
		return "", refuse(TagNotAnnotated, "release %s of %s is a lightweight tag, which states no fingerprint, and %s is empty: give the fingerprint of the tree with --content-hash, or tag the release with its message", want.Version, clip(want.Source), field)
	}
	msg, err := ParseTagMessage(info.Message)
	if err != nil {
		if want.ContentHash != "" {
			return "", nil
		}
		return "", err
	}
	if want.Name != "" && msg.Rulebook != want.Name {
		return "", refuse(TagMessageBad, "the tag v%s of %s says it is a release of %s, and the release wanted is of %s", want.Version, clip(want.Source), clip(msg.Rulebook), clip(want.Name))
	}
	if msg.Version != want.Version {
		return "", refuse(TagMessageBad, "the tag v%s of %s says it is release %s", want.Version, clip(want.Source), msg.Version)
	}
	if msg.Fingerprint == "" && want.ContentHash == "" {
		return "", refuse(HashEmpty, "the tag v%s of %s states no \"fingerprint: \" line, and %s is empty: give the fingerprint of the tree with --content-hash", want.Version, clip(want.Source), field)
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
// order of path, as the release holds them: each must be a plain file within
// the bound a release file is read to, and the tree no more than MaxEntries
// of them. The contract is the bundle's own; a major newer than this
// engine's ends not ready.
func listTree(tree port.Tree, book model.Root) (List, error) {
	entries, err := tree.List(book, "", model.Every)
	if err != nil {
		return List{}, fmt.Errorf("list the release's files: %w", err)
	}
	out := List{}
	for _, e := range entries {
		switch {
		case e.Special || e.Link:
			return List{}, refuse(FileNotPlain, "the release's %s is no plain file or folder (a link, a pipe or a device), and is not read", clip(e.Path))
		case e.Dir:
			continue
		case e.Size > MaxFile:
			return List{}, refuse(FileNotPlain, "the release's %s holds %d bytes, over the %d a release file may, and is not read", clip(e.Path), e.Size, MaxFile)
		case len(out.Files) >= MaxEntries:
			return List{}, refuse(FileNotPlain, "the release holds more than the %d files a release may", MaxEntries)
		}
		data, err := tree.ReadSoleWithin(book, e.Path, MaxFile)
		if err != nil {
			return List{}, readFault(e.Path, err, FileNotPlain)
		}
		out.Files = append(out.Files, Entry{Path: e.Path, Digest: digest.Hex(data)})
		if e.Path == BundlePath {
			if out.Contract, out.Format, err = contractOf(data); err != nil {
				return List{}, err
			}
		}
	}
	slices.SortFunc(out.Files, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	if out.Contract == "" {
		return List{}, refuse(FileNotPlain, "the release holds no %s, so no contract it is written to is known and none of its rules can be read", BundlePath)
	}
	return out, contractReads(out.Contract)
}

// BundlePath is the release's bundle, relative to its root: the file whose
// contract field names the contract the release is written to.
const BundlePath = "bundle.json"

// contractOf is the contract version of the bundle's bytes, its own
// top-level "contract" member, and the rulebook format, its top-level
// "format" member: 0 when the bundle states none yet.
func contractOf(bundle []byte) (string, int, error) {
	doc, err := ordered.ParseStrict(bundle)
	head, ok := doc.(*ordered.Map)
	if err != nil || !ok {
		return "", 0, refuse(FileNotPlain, "%s is not a JSON document with a \"contract\" member", BundlePath)
	}
	contract, isText := head.Val("contract").(string)
	if _, cerr := contractLine("contract " + contract); !isText || cerr != nil {
		return "", 0, refuse(FileNotPlain, "%s: contract %q is not a version major.minor", BundlePath, clip(contract))
	}
	format := 0
	if v, has := head.Get("format"); has {
		n, ok := v.(int64)
		if !ok || n < 0 || n >= 1<<31 {
			return "", 0, refuse(FileNotPlain, "%s: format %s is not a whole number", BundlePath, clip(ordered.Repr(v)))
		}
		format = int(n)
	}
	return contract, format, nil
}

// contractReads ends not ready on a contract of any other major than this
// engine's: it reads its own alone.
func contractReads(contract string) error {
	theirs, _, _ := strings.Cut(contract, ".")
	mine, _, _ := strings.Cut(model.ContractVersion, ".")
	t, err := strconv.Atoi(theirs)
	if err != nil {
		return refuse(FileNotPlain, "contract %q has no whole major", clip(contract))
	}
	m, err := strconv.Atoi(mine)
	if err != nil {
		return fmt.Errorf("this engine's contract %q has no whole major: %w", model.ContractVersion, err)
	}
	if t != m {
		return &NotReady{What: "contract", Theirs: contract, Ours: model.ContractVersion,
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

// readList reads the digest list of the release at book, to its bound.
func readList(tree port.Tree, book model.Root) ([]byte, error) {
	e, err := tree.Stat(book, ListPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, refuse(ListMissing, "the release holds no %s, the list of its files by digest, so nothing in it can be held to the content hash", ListPath)
	case err != nil:
		return nil, fmt.Errorf("stat %s: %w", ListPath, err)
	case e.Dir || e.Special || e.Link:
		return nil, refuse(FileNotPlain, "the release's %s is no plain file", ListPath)
	case e.Size > MaxList:
		return nil, refuse(ListMalformed, "%s holds %d bytes, over the %d a digest list may", ListPath, e.Size, MaxList)
	}
	data, err := tree.ReadSoleWithin(book, ListPath, MaxList)
	if err != nil {
		return nil, readFault(ListPath, err, ListMissing)
	}
	return data, nil
}

// readFault turns an error reading the file at p into a refusal: missing,
// with a second name, or reached through a link; anything else is an
// adapter's failure, said as it is.
func readFault(p string, err error, missing Cause) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(missing, "the release holds no %s, which its digest list names", p)
	case errors.Is(err, port.ErrManyNames):
		return refuse(FileNotPlain, "the release's %s has a second name, by a hard link, and is not read", p)
	case errors.Is(err, port.ErrOutside), errors.Is(err, port.ErrLinked):
		return refuse(FileNotPlain, "the release's %s is reached through a link, and is not read", p)
	}
	return fmt.Errorf("read %s of the release: %w", p, err)
}

// versions ends not ready on a format or a contract this engine does not
// read: a format newer than model.FormatVersion or older than the one
// before it, and a contract of a newer major than model.ContractVersion.
func versions(l List) error {
	ours := model.FormatVersion
	if l.Format > ours || l.Format < ours-1 {
		which := "newer"
		if l.Format < ours {
			which = "older"
		}
		return &NotReady{What: "format", Theirs: strconv.Itoa(l.Format), Ours: strconv.Itoa(ours),
			Msg: fmt.Sprintf("the release is written in format %d, %s than this engine reads (format %d, and %d before it): not ready", l.Format, which, ours, ours-1)}
	}
	theirs, _, _ := strings.Cut(l.Contract, ".")
	mine, _, _ := strings.Cut(model.ContractVersion, ".")
	t, err := strconv.Atoi(theirs)
	if err != nil {
		return refuse(ListMalformed, "%s: contract %q has no whole major", ListPath, clip(l.Contract))
	}
	m, err := strconv.Atoi(mine)
	if err != nil {
		return fmt.Errorf("this engine's contract %q has no whole major: %w", model.ContractVersion, err)
	}
	if t != m {
		return &NotReady{What: "contract", Theirs: l.Contract, Ours: model.ContractVersion,
			Msg: "the release is written to contract " + l.Contract + ", another major than this engine reads (contract " + model.ContractVersion + "): not ready"}
	}
	return nil
}

// holds holds the tree at book to l: every entry a plain file or a folder,
// every file listed, every listed file there, within its bound and with its
// digest. Each list is in byte order, so the first fault named is the same
// on every run.
func holds(tree port.Tree, book model.Root, l List) error {
	entries, err := tree.List(book, "", model.Every)
	if err != nil {
		return fmt.Errorf("list the release's files: %w", err)
	}
	listed := make(map[string]string, len(l.Files))
	for _, f := range l.Files {
		listed[f.Path] = f.Digest
	}
	there := make(map[string]model.Entry, len(entries))
	for _, e := range entries {
		switch {
		case e.Special || e.Link:
			return refuse(FileNotPlain, "the release's %s is no plain file or folder (a link, a pipe or a device), and is not read", clip(e.Path))
		case e.Dir || e.Path == ListPath:
			continue
		}
		if _, ok := listed[e.Path]; !ok {
			return refuse(FileUnlisted, "the release holds %s, which its digest list does not name: a file the content hash does not cover is never read", clip(e.Path))
		}
		there[e.Path] = e
	}
	for _, f := range l.Files {
		if _, ok := there[f.Path]; !ok {
			return refuse(FileMissing, "the release holds no %s, which its digest list names", f.Path)
		}
	}
	for _, f := range l.Files {
		if there[f.Path].Size > MaxFile {
			return refuse(FileNotPlain, "the release's %s holds %d bytes, over the %d a release file may, and is not read", f.Path, there[f.Path].Size, MaxFile)
		}
		data, err := tree.ReadSoleWithin(book, f.Path, MaxFile)
		if err != nil {
			return readFault(f.Path, err, FileMissing)
		}
		if got := digest.Hex(data); got != f.Digest {
			return refuse(FileChanged, "the release's %s has the digest %s, and its digest list gives %s: the file changed after the list was written", f.Path, got, f.Digest)
		}
	}
	return nil
}
