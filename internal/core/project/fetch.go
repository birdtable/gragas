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

// fetching is the pin fetch reads, the run's remote and what it answers.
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
func readRelease(tree port.Tree, names port.FileNames, medium port.Medium, remote port.Remote, start, pinFile string) (fetching, bool, error) {
	_, pinPath, _, pin, r, err := readPin(tree, start, pinFile, pinReader{first: true, names: names})
	if err != nil {
		return fetching{}, false, err
	}
	f := fetching{medium: medium, remote: remote, r: r, pin: pin,
		out: model.Fetch{Schema: model.FetchSchema, Pin: pinPath, Rulebook: pin.Rulebook}}
	if pin.Version == "" {
		f.out.State = model.FetchFolder
		return f, true, nil
	}
	f.out.Version, f.out.Source, f.out.ContentHash = pin.Version, pin.Source, pin.ContentHash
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
// around start names, from the releases cache alone: Remote.Fetched and
// Remote.Sum, never Fetch, so a dry run reaches no network and changes
// nothing. The pin is found and read as Load finds it, but a pin with a
// version and no content_hash is read, as a first pin (FetchFirst).
// A folder's pin is FetchFolder; a release the cache has no copy of is
// FetchMissing; a copy with the pin's hash is FetchHeld, and one with
// another, FetchChanged, naming its Sum.
func FetchPlan(ctx context.Context, tree port.Tree, names port.FileNames, medium port.Medium, remote port.Remote, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, medium, remote, start, pinFile)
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
// removed by Remote.Discard and the release fetched afresh (Again). A
// fresh copy with the pin's sum is FetchPlaced; with another it is removed
// and refused, a *HashRefused at the content_hash line naming both. A first
// pin's release is fetched, summed and removed, and its Sum is the
// content_hash to write: fetch never writes the pin.
func Fetch(ctx context.Context, tree port.Tree, names port.FileNames, medium port.Medium, remote port.Remote, start, pinFile string) (model.Fetch, error) {
	f, done, err := readRelease(tree, names, medium, remote, start, pinFile)
	if err != nil || done {
		return f.out, err
	}
	held, sum, err := f.held(ctx)
	switch {
	case err != nil:
		return model.Fetch{}, err
	case held != "" && f.pin.ContentHash != "" && sum == f.pin.ContentHash:
		f.out.State, f.out.Sum = model.FetchHeld, sum
		return f.out, nil
	case held != "":
		// A changed copy, or one a first pin never vouched for, is never kept
		// and never summed as the release: it is removed and fetched afresh.
		if err := f.discard(ctx, held); err != nil {
			return model.Fetch{}, err
		}
		f.out.Again = f.pin.ContentHash != ""
	}
	placed, err := f.medium.Release(ctx, f.pin.Source, f.pin.Version)
	if err != nil {
		return model.Fetch{}, fmt.Errorf("%s: fetch release %s of %s from %s: %w", f.r.file, f.pin.Version, f.pin.Rulebook, f.pin.Source, err)
	}
	book := placed.Root
	sum, err = f.sum(ctx, book)
	if err != nil {
		return model.Fetch{}, errors.Join(err, f.discard(ctx, book))
	}
	f.out.Sum = sum
	switch {
	case f.pin.ContentHash == "":
		f.out.State = model.FetchFirst
		return f.out, f.discard(ctx, book)
	case sum != f.pin.ContentHash:
		refused := &HashRefused{Finding{Path: f.r.file, Line: f.r.line("content_hash"), Msg: fmt.Sprintf(
			"release %s of %s from %s has content hash %s, and the pin's content_hash is %s: the tag names another tree than the pin, and the copy is removed: write the content_hash the rulebook's publisher gives for this release",
			f.pin.Version, f.pin.Rulebook, f.pin.Source, sum, f.pin.ContentHash)}}
		return f.out, errors.Join(refused, f.discard(ctx, book))
	}
	f.out.State = model.FetchPlaced
	return f.out, nil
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
	return &NotReady{Why: fmt.Sprintf("%s:%d: release %s of %s is read from the releases cache through git, and the settings name no git: set programs.git in the settings file, or GRAGAS_GIT, to the absolute path of git", r.file, r.line("version"), pin.Version, pin.Rulebook), Err: err}
}
