package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// HashRefused is a release fetched afresh whose tree has another hash than
// the pin's content_hash, at that line, naming both. The copy is removed
// again, and fetch ends refused.
type HashRefused struct{ Finding }

func (e *HashRefused) Error() string { return e.String() }

// Word is the closing word a release refused ends on.
func (e *HashRefused) Word() model.Word { return model.Refused }

// Observed is what was seen: the pin's line, the two hashes and the copy
// removed.
func (e *HashRefused) Observed() string { return e.String() }

// Hint is the line to type once the pin names the hash its publisher gives.
func (e *HashRefused) Hint() string { return FetchLine }

// TagRefused is a first pin's release that is not what its tag states: the
// tag's message states another fingerprint than the release's files have,
// named with it, or names another rulebook or version than the pin, or states
// a fingerprint in a way that cannot be read. It is at the pin's line, the
// copy is removed again, no hash is answered to write, and fetch ends refused.
type TagRefused struct{ Finding }

func (e *TagRefused) Error() string { return e.String() }

// Word is the closing word a release refused ends on.
func (e *TagRefused) Word() model.Word { return model.Refused }

// Observed is what was seen: the pin's line, what the tag states, what the
// files have and the copy removed.
func (e *TagRefused) Observed() string { return e.String() }

// Hint is whom to ask: no hash a person could write makes this release the
// one its tag states.
func (e *TagRefused) Hint() string {
	return "ask the rulebook's publisher about this release, and write no content_hash for it"
}

// Stated answers the fingerprint the tag of release version of rulebook states
// for its files, "" for a tag that states none, and an error for one that
// names another rulebook or version, or states a fingerprint in a way that
// cannot be read. The form of a tag's message is core/release's, which this
// package does not import, so Fetch is handed the reader.
type Stated func(info model.TagInfo, rulebook, version string) (string, error)

// FetchFrom is what Fetch brings a release with: the two ports it is read
// through, and the reader of what its tag states, which a first pin is held
// to.
type FetchFrom struct {
	port.Readers
	Stated Stated
}

// errNoStated is a first pin fetched by a caller that handed no reader of the
// tag: its hash is not answered unheld.
var errNoStated = errors.New("nothing here reads what the release's tag states, so a first pin has nothing to be held to")

// fetching is the pin fetch reads, the medium its release is looked for
// through, the run's remote and what it answers.
type fetching struct {
	medium port.Medium
	remote port.Remote
	r      pinReader
	pin    model.Pin
	out    model.Fetch
}

// readRelease finds the pin around start as Load does, reading a version
// with no content_hash as a first pin, and answers what fetch reads. A pin
// of a folder answers done with FetchFolder, and reaches no Remote.
func readRelease(tree port.Tree, names port.FileNames, rd port.Readers, start, pinFile string) (fetching, bool, error) {
	root, pinPath, folder, pin, r, err := readPin(tree, start, pinFile, pinReader{first: true, names: names})
	if err != nil {
		return fetching{}, false, err
	}
	f := fetching{medium: rd.Medium, remote: rd.Remote, r: r, pin: pin,
		out: model.Fetch{Schema: model.FetchSchema, Pin: pinPath, Rulebook: pin.Rulebook}}
	if pin.Version == "" {
		f.out.State = model.FetchFolder
		return f, true, nil
	}
	f.out.Version, f.out.Source, f.out.ContentHash = pin.Version, pin.Source, pin.ContentHash
	lock, err := lockPlaced(tree, rd, root, folder)
	if err != nil {
		lock = nil // a refused lock names no place, and the release is fetched without it
	}
	f.medium = mediumFor(rd, root, pin, lock)
	return f, false, nil
}

// Place is the repository's root around start and the folder that holds
// .gragas/ in it, slash-separated and relative to the root, found and read
// as Load finds the pin, a pin with no content_hash among them: where fetch
// keeps the project's state file.
func Place(tree port.Tree, names port.FileNames, start, pinFile string) (model.Root, string, error) {
	root, _, folder, _, _, err := readPin(tree, start, pinFile, pinReader{first: true, names: names})
	return root, folder, err
}

// FetchPlan says what fetch with --apply would do for the release the pin
// around start names, from the releases cache alone: Medium.Held and
// Remote.Sum, never a fetch, so a dry run reaches no network and changes
// nothing in the project. The medium may fill the cache from the installed
// package, and the release is then held. The pin is found and read as Load finds it, but a pin with a
// version and no content_hash is read, as a first pin (FetchFirst).
// A folder's pin is FetchFolder; a release the cache has no copy of is
// FetchMissing; a copy with the pin's hash is FetchHeld, and one with
// another, FetchChanged, naming its Sum.
func FetchPlan(ctx context.Context, tree port.Tree, names port.FileNames, rd port.Readers, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, rd, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	if f.pin.ContentHash == "" {
		f.out.State = model.FetchFirst
		return f.out, nil
	}
	held, sum, err := f.held(ctx)
	switch {
	case err != nil:
		return model.Fetch{}, err
	case held == "":
		f.out.State = model.FetchMissing
	case sum == f.pin.ContentHash:
		f.out.State, f.out.Sum = model.FetchHeld, sum
	default:
		f.out.State, f.out.Sum = model.FetchChanged, sum
	}
	return f.out, nil
}

// Fetch fetches the release the pin around start names into the releases
// cache, read as FetchPlan reads it, and keeps the copy only when its tree's
// sum is the pin's content_hash. A copy already cached with that sum is
// FetchHeld and nothing is fetched. A cached copy with another sum is
// removed by Remote.Discard and the release placed afresh (Again): from the
// installed package where the medium finds it there, or fetched. A
// fresh copy with the pin's sum is FetchPlaced; with another it is removed
// and refused, a *HashRefused at the content_hash line naming both. A first
// pin's release is fetched, summed and removed, and its Sum is the
// content_hash to write: fetch never writes the pin. It is held to what
// its tag states first, the rulebook, the version and the fingerprint, and one
// that differs is a *TagRefused with no Sum. HeldTo says whether the tag
// states a fingerprint at all.
func Fetch(ctx context.Context, tree port.Tree, names port.FileNames, from FetchFrom, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, from.Readers, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	if found, err := f.kept(ctx); err != nil {
		return model.Fetch{}, err
	} else if found {
		return f.out, nil
	}
	placed, err := f.medium.Release(ctx, f.pin.Source, f.pin.Version)
	if err != nil {
		return model.Fetch{}, fmt.Errorf("%s: fetch release %s of %s from %s: %w", f.r.file, f.pin.Version, f.pin.Rulebook, f.pin.Source, err)
	}
	book := placed.Root
	sum, err := f.sum(ctx, book)
	if err != nil {
		return model.Fetch{}, errors.Join(err, f.discard(ctx, book))
	}
	if f.pin.ContentHash == "" {
		to, err := f.heldToTag(placed.Info, sum, from.Stated)
		if err != nil {
			return f.out, errors.Join(err, f.discard(ctx, book))
		}
		f.out.State, f.out.Sum, f.out.HeldTo = model.FetchFirst, sum, to
		return f.out, f.discard(ctx, book)
	}
	f.out.Sum = sum
	if sum != f.pin.ContentHash {
		refused := &HashRefused{finding(f.r.file, f.r.at,
			"release %s of %s from %s has content hash %s, and the pin's content_hash is %s: the tag names another tree than the pin, and the copy is removed: write the content_hash the rulebook's publisher gives for this release",
			f.pin.Version, f.pin.Rulebook, f.pin.Source, sum, f.pin.ContentHash)}
		return f.out, errors.Join(refused, f.discard(ctx, book))
	}
	f.out.State = model.FetchPlaced
	return f.out, nil
}

// copies is how many copies of one release there are to look at: the fetched
// one, the filled one, and the one the installed package fills.
const copies = 3

// kept reports whether a copy with the pin's content_hash is there without a
// fetch, and sets what fetch answers of it. A changed copy, or one a first pin
// never vouched for, is never kept and never summed as the release: it is
// removed, and the release looked for again, so a copy placed after that is
// FetchPlaced.
func (f *fetching) kept(ctx context.Context) (bool, error) {
	for range copies {
		held, sum, err := f.held(ctx)
		if err != nil || held == "" {
			return false, err
		}
		if f.pin.ContentHash != "" && sum == f.pin.ContentHash {
			f.out.State, f.out.Sum = model.FetchHeld, sum
			if f.out.Again {
				f.out.State = model.FetchPlaced
			}
			return true, nil
		}
		if err := f.discard(ctx, held); err != nil {
			return false, err
		}
		if f.pin.ContentHash == "" {
			return false, nil
		}
		f.out.Again = true
	}
	return false, nil
}

// heldToTag holds a first pin's release, whose files have the sum sum, to the
// rulebook, the version and the fingerprint its tag states, and answers what
// the sum was held to: nothing, for a tag that states no fingerprint.
func (f fetching) heldToTag(info model.TagInfo, sum string, stated Stated) (model.FetchHeldTo, error) {
	if stated == nil {
		return "", errNoStated
	}
	want, err := stated(info, f.pin.Rulebook, f.pin.Version)
	switch {
	case err != nil:
		return "", &TagRefused{finding(f.r.file, f.r.at,
			"release %s of %s has content hash %s, and cannot be held to its tag: %v: the copy is removed",
			f.pin.Version, f.pin.Rulebook, sum, err)}
	case want == "":
		return model.FetchHeldToNothing, nil
	case want != sum:
		return "", &TagRefused{finding(f.r.file, f.r.at,
			"release %s of %s has content hash %s, and its tag states the fingerprint %s: the release is not what its tag states, and the copy is removed",
			f.pin.Version, f.pin.Rulebook, sum, want)}
	}
	return model.FetchHeldToTag, nil
}

// held is the cache's copy of the tag and its sum, or "" when there is none.
func (f fetching) held(ctx context.Context) (model.Root, string, error) {
	got, err := f.medium.Held(ctx, f.pin.Source, f.pin.Version)
	book := got.Root
	if errors.Is(err, port.ErrNotFetched) {
		return "", "", nil
	} else if errors.Is(err, port.ErrUnavailable) {
		return "", "", noGit(f.r, f.pin, err)
	} else if err != nil {
		return "", "", fmt.Errorf("%s: read release %s of %s from the releases cache: %w", f.r.file, f.pin.Version, f.pin.Rulebook, err)
	}
	sum, err := f.sum(ctx, book)
	return book, sum, err
}

func (f fetching) sum(ctx context.Context, book model.Root) (string, error) {
	sum, err := f.remote.Sum(ctx, book)
	if err != nil {
		return "", fmt.Errorf("%s: sum the copy of release %s of %s: %w", f.r.file, f.pin.Version, f.pin.Rulebook, err)
	}
	return sum, nil
}

func (f fetching) discard(ctx context.Context, book model.Root) error {
	if err := f.remote.Discard(ctx, book); err != nil {
		return fmt.Errorf("%s: remove the copy of release %s of %s from the releases cache: %w", f.r.file, f.pin.Version, f.pin.Rulebook, err)
	}
	return nil
}

// noGit is the release pin names, read by r, with no git to read the cache
// through, a Remote that answered err, port.ErrUnavailable: not ready,
// naming the setting and GRAGAS_GIT.
func noGit(r pinReader, pin model.Pin, err error) error {
	return &NotReady{Why: fmt.Sprintf("%s:%d: release %s of %s is read from the releases cache through git, and the settings name no git: set programs.git in the settings file, or GRAGAS_GIT, to the absolute path of git", r.file, r.at, pin.Version, pin.Rulebook), Err: err}
}
