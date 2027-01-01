package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// HashRefused is a release fetched afresh whose tree has another hash than
// the one it is held to, the lock's fingerprint, at the pin's line, naming
// both. The copy is removed again, and fetch ends refused.
type HashRefused struct{ Finding }

func (e *HashRefused) Error() string { return e.String() }

// Word is the closing word a release refused ends on.
func (e *HashRefused) Word() model.Word { return model.Refused }

// Observed is what was seen: the pin's line, the two hashes and the copy
// removed.
func (e *HashRefused) Observed() string { return e.String() }

// Hint is whom to ask: fetching again cannot mend a tag that was moved.
func (e *HashRefused) Hint() string {
	return "ask the rulebook's publisher whether the release was changed"
}

// TagRefused is a release that is not what its tag states: the tag's message
// states another fingerprint than the release's files have, named with it, or
// names another rulebook or version than the pin, or states a fingerprint in a
// way that cannot be read. It is at the pin's line, the copy is removed again,
// no sum is answered, and fetch ends refused.
type TagRefused struct{ Finding }

func (e *TagRefused) Error() string { return e.String() }

// Word is the closing word a release refused ends on.
func (e *TagRefused) Word() model.Word { return model.Refused }

// Observed is what was seen: the pin's line, what the tag states, what the
// files have and the copy removed.
func (e *TagRefused) Observed() string { return e.String() }

// Hint is whom to ask: nothing a person could write makes this release the
// one its tag states.
func (e *TagRefused) Hint() string {
	return "ask the rulebook's publisher about this release, and take it into no project"
}

// Stated answers the fingerprint the tag of release version of rulebook states
// for its files, "" for a tag that states none, and an error for one that
// names another rulebook or version, or states a fingerprint in a way that
// cannot be read. The form of a tag's message is core/release's, which this
// package does not import, so Fetch is handed the reader.
type Stated func(info model.TagInfo, rulebook, version string) (string, error)

// FetchFrom is what Fetch brings a release with: the two ports it is read
// through, and the reader of what its tag states, which a release fetched is
// held to.
type FetchFrom struct {
	port.Readers
	Stated Stated
	// Lock is the project's lock, which Fetch and FetchPlan hold its release
	// to. Hash is what FetchAt holds the pin's release to, "" for none.
	Lock *model.LockRecord
	Hash string
	// Entry is the pin's rulebook whose release is brought, 0 for the first.
	Entry int
}

// errNoStated is a release fetched by a caller that handed no reader of the
// tag: it is not taken unheld.
var errNoStated = errors.New("nothing here reads what the release's tag states, so the release has nothing to be held to")

// fetching is the pin fetch reads, the run's remote and what it answers.
type fetching struct {
	medium port.Medium
	remote port.Remote
	r      pinReader
	folder string
	pin    model.Pin
	out    model.Fetch
	// relisted is Loaded.Relisted of the entry fetched.
	relisted bool
}

// readRelease finds the pin around start as Load does and answers what fetch
// reads. A pin of a folder answers done with FetchFolder, and reaches no
// Remote.
func readRelease(tree port.Tree, names port.FileNames, from *FetchFrom, start, pinFile string) (fetching, bool, error) {
	_, pinPath, folder, pin, r, err := readPin(tree, start, pinFile, pinReader{names: names})
	if err != nil {
		return fetching{}, false, err
	}
	// of a pin of several, one entry and the lock of its release alone
	of := Loaded{Pin: pin, Records: Records{Lock: from.Lock}}.Of(from.Entry)
	pin, from.Lock = of.Pin, of.Records.Lock
	f := fetching{medium: from.Medium, remote: from.Remote, r: r, folder: folder, pin: pin, relisted: of.Relisted,
		out: model.Fetch{Schema: model.FetchSchema, Pin: pinPath, Rulebook: pin.Rulebook}}
	if pin.Version == "" {
		f.out.State = model.FetchFolder
		return f, true, nil
	}
	f.out.Version, f.out.Source = pin.Version, pin.Source
	return f, false, nil
}

// atLock points f at the release lock holds, which every reading command
// reads: fetch brings it, held to the lock's fingerprint. No lock is not
// ready, and a lock of another rulebook is refused, as AtLock says both.
func (f *fetching) atLock(lock *model.LockRecord) error {
	if err := lockOf(f.out.Pin, f.folder, f.pin, lock, f.relisted); err != nil {
		return err
	}
	f.out.Version, f.out.ContentHash = lock.ReleaseVersion(), lock.First().Fingerprint
	return nil
}

// Place is the repository's root around start and the folder that holds
// .gragas/ in it, slash-separated and relative to the root, found and read
// as Load finds the pin: where fetch keeps the project's state file.
func Place(tree port.Tree, names port.FileNames, start, pinFile string) (model.Root, string, error) {
	root, _, folder, _, _, err := readPin(tree, start, pinFile, pinReader{names: names})
	return root, folder, err
}

// FetchPlan says what fetch with --apply would do for the releases the pin
// around start and its lock name, from the releases cache alone: Medium.Held
// and Remote.Sum, never a fetch, so a dry run reaches no network and changes
// nothing. A folder's pin is FetchFolder; a release the cache has no copy of
// is FetchMissing; a copy of the lock's release with the lock's fingerprint is
// FetchHeld, and one with another, FetchChanged, naming its Sum. A pin that
// names another version than the lock has that release in Pinned.
func FetchPlan(ctx context.Context, tree port.Tree, names port.FileNames, from FetchFrom, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, &from, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	lock := from.Lock
	if err := f.atLock(lock); err != nil {
		return model.Fetch{}, err
	}
	got, sum, err := f.held(ctx, f.out.Version)
	switch {
	case err != nil:
		return model.Fetch{}, err
	case got.Root == "":
		f.out.State = model.FetchMissing
	case sum == lock.First().Fingerprint:
		f.out.State, f.out.Sum = model.FetchHeld, sum
	default:
		f.out.State, f.out.Sum = model.FetchChanged, sum
	}
	if f.pin.Version != f.out.Version {
		state, sum, _, err := f.pinnedCopy(ctx, f.pin.Version, from.Stated)
		if err != nil {
			return model.Fetch{}, err
		}
		f.out.Pinned = &model.FetchPinned{Version: f.pin.Version, State: state, Sum: sum}
	}
	return f.out, nil
}

// Fetch fetches the releases the pin around start and its lock name into the
// releases cache. The lock's release is kept only when its tree's sum is the
// lock's fingerprint and its tag states no other. A copy already cached with
// that sum is FetchHeld and nothing is fetched. A cached copy with another sum
// is removed by Remote.Discard and the release fetched afresh (Again). A fresh
// copy with the fingerprint is FetchPlaced; with another it is removed and
// refused, a *HashRefused naming both. Where the pin names another version
// than the lock, that release is brought too, held to the fingerprint its tag
// states, and said in Pinned: one whose tag states none is FetchFirst, a copy
// fetched for it is not kept and one already cached stays. A release that is
// not what its tag states is a *TagRefused.
func Fetch(ctx context.Context, tree port.Tree, names port.FileNames, from FetchFrom, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, &from, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	lock := from.Lock
	if err := f.atLock(lock); err != nil {
		return model.Fetch{}, err
	}
	got, err := f.bring(ctx, f.out.Version, lock.First().Fingerprint, from.Stated, false)
	if err != nil {
		return f.out, err
	}
	f.out.State, f.out.Sum, f.out.Again = got.state, got.sum, got.again
	if f.pin.Version != f.out.Version {
		pinned, err := f.bringPinned(ctx, f.pin.Version, from.Stated)
		if err != nil {
			return f.out, err
		}
		f.out.Pinned = &model.FetchPinned{Version: f.pin.Version, State: pinned.state, Sum: pinned.sum}
	}
	return f.out, nil
}

// FetchAt fetches the release the pin around start names, held to hash and to
// no lock, and keeps the copy only on that sum: for a repository that holds a
// release's hash in a file of its own. With no hash the release is fetched,
// summed and removed, and Sum is the hash to write: FetchFirst. It is held to
// what its tag states first, the rulebook, the version and the fingerprint,
// and HeldTo says whether the tag states a fingerprint at all.
func FetchAt(ctx context.Context, tree port.Tree, names port.FileNames, from FetchFrom, start, pinFile string) (model.Fetch, error) {
	hash := from.Hash
	f, done, err := readRelease(tree, names, &from, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	f.out.ContentHash = hash
	got, err := f.bring(ctx, f.pin.Version, hash, from.Stated, false)
	if err != nil {
		return f.out, err
	}
	f.out.State, f.out.Sum, f.out.Again, f.out.HeldTo = got.state, got.sum, got.again, got.to
	return f.out, nil
}

// brought is one release as bring left it.
type brought struct {
	state model.FetchState
	sum   string
	again bool
	to    model.FetchHeldTo
}

// bring is release version of the pin's rulebook brought into the cache and
// kept only on the sum want, as Fetch says. With no want it is fetched,
// summed, held to its tag and removed, but with keepStated one whose tag
// states its fingerprint is kept, FetchPlaced.
func (f fetching) bring(ctx context.Context, version, want string, stated Stated, keepStated bool) (brought, error) {
	var out brought
	got, sum, err := f.held(ctx, version)
	held := got.Root
	switch {
	case err != nil:
		return out, err
	case held != "" && want != "" && sum == want:
		return brought{state: model.FetchHeld, sum: sum}, nil
	case held != "":
		// A changed copy, or one nothing vouched for, is never kept and never
		// summed as the release: it is removed and fetched afresh.
		if err := f.discard(ctx, version, held); err != nil {
			return out, err
		}
		out.again = want != ""
	}
	placed, err := f.medium.Release(ctx, f.pin.Source, version)
	if err != nil {
		return out, fmt.Errorf("%s: fetch release %s of %s from %s: %w", f.r.file, version, f.pin.Rulebook, f.pin.Source, model.FetchLateNext(err))
	}
	book := placed.Root
	sum, err = f.sum(ctx, version, book)
	if err != nil {
		return out, errors.Join(err, f.discard(ctx, version, book))
	}
	if want != "" && sum != want {
		refused := &HashRefused{finding(f.r.file, f.r.at,
			"release %s of %s from %s has content hash %s, and it is held to %s: the tag names another tree than the one accepted, and the copy is removed",
			version, f.pin.Rulebook, f.pin.Source, sum, want)}
		return out, errors.Join(refused, f.discard(ctx, version, book))
	}
	to, err := f.heldToTag(version, placed.Info, sum, stated)
	if err != nil {
		return out, errors.Join(err, f.discard(ctx, version, book))
	}
	out.sum, out.to = sum, to
	if want == "" && (!keepStated || to != model.FetchHeldToTag) {
		out.state = model.FetchFirst
		return out, f.discard(ctx, version, book)
	}
	out.state = model.FetchPlaced
	return out, nil
}

// heldToTag holds release version, whose files have the sum sum, to the
// rulebook, the version and the fingerprint its tag states, and answers what
// the sum was held to: nothing, for a tag that states no fingerprint.
func (f fetching) heldToTag(version string, info model.TagInfo, sum string, stated Stated) (model.FetchHeldTo, error) {
	if stated == nil {
		return "", errNoStated
	}
	want, err := stated(info, f.pin.Rulebook, version)
	switch {
	case err != nil:
		return "", &TagRefused{finding(f.r.file, f.r.at,
			"release %s of %s has content hash %s, and cannot be held to its tag: %v: the copy is removed",
			version, f.pin.Rulebook, sum, err)}
	case want == "":
		return model.FetchHeldToNothing, nil
	case want != sum:
		return "", &TagRefused{finding(f.r.file, f.r.at,
			"release %s of %s has content hash %s, and its tag states the fingerprint %s: the release is not what its tag states, and the copy is removed",
			version, f.pin.Rulebook, sum, want)}
	}
	return model.FetchHeldToTag, nil
}

// held is the cache's copy of the tag of release version and its sum, with no
// Root when there is none, or none the cache can be read for.
func (f fetching) held(ctx context.Context, version string) (model.Placed, string, error) {
	got, err := f.medium.Held(ctx, f.pin.Source, version)
	if errors.Is(err, port.ErrNotFetched) || errors.Is(err, port.ErrCacheUnread) {
		return model.Placed{}, "", nil
	} else if errors.Is(err, port.ErrUnavailable) {
		pin := f.pin
		pin.Version = version
		return model.Placed{}, "", noGit(f.r, pin, err)
	} else if err != nil {
		return model.Placed{}, "", fmt.Errorf("%s: read release %s of %s from the releases cache: %w", f.r.file, version, f.pin.Rulebook, err)
	}
	sum, err := f.sum(ctx, version, got.Root)
	return got, sum, err
}

func (f fetching) sum(ctx context.Context, version string, book model.Root) (string, error) {
	sum, err := f.remote.Sum(ctx, book)
	if err != nil {
		return "", fmt.Errorf("%s: sum the copy of release %s of %s: %w", f.r.file, version, f.pin.Rulebook, err)
	}
	return sum, nil
}

func (f fetching) discard(ctx context.Context, version string, book model.Root) error {
	if err := f.remote.Discard(ctx, book); err != nil {
		return fmt.Errorf("%s: remove the copy of release %s of %s from the releases cache: %w", f.r.file, version, f.pin.Rulebook, err)
	}
	return nil
}

// noGit is the release pin names, read by r, with no git to read the cache
// through, a Remote that answered err, port.ErrUnavailable: not ready,
// saying how to name git.
func noGit(r pinReader, pin model.Pin, err error) error {
	return &NotReady{Why: fmt.Sprintf("%s:%d: release %s of %s is read from the releases cache through git, and the settings name no git: %s", r.file, r.at, pin.Version, pin.Rulebook, model.NameGitAfter(err)), Err: err}
}
