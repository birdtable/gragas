package release

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Held is the release want names as the releases cache already holds it,
// held to every check Fetch makes, for a run that fetches nothing: a check,
// or a plan without --apply. A release the cache does not hold is
// port.ErrNotFetched, whatever the pin's content hash, since there is no
// copy to hold to it; a run with no git is *NotReady. A copy the cache
// holds is held to the pin's content hash, an empty or malformed one
// refused, and a copy that fails a check is refused as Fetch refuses it,
// and left in the cache, since a run that fetches nothing removes nothing:
// the next Fetch removes it and fetches it again.
func Held(ctx context.Context, remote port.Remote, tree port.Tree, cache string, want Want) (Fetched, error) {
	if want.Source == "" || !semverRE.MatchString(want.Version) {
		return Fetched{}, WantForm(want)
	}
	root, err := remote.Fetched(ctx, want.Source, "v"+want.Version)
	if errors.Is(err, port.ErrNotFetched) {
		return Fetched{}, err
	}
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	if err := WantForm(want); err != nil {
		return Fetched{}, err
	}
	return verify(ctx, remote, tree, cache, root, want)
}

// HoldList is the release at book held to its own digest list, as Held holds
// a pinned copy, but with no content hash to hold the list to: the list is
// read and its format and contract accepted, every file of the copy must be a
// plain file the list names, every listed file must be there within its
// bound and with its digest, and a file the list does not name is refused.
// It answers the list. It says a file changed or was added or removed after
// the list was written; it cannot say the list was rewritten with them, for
// that is what a hash of the list or of the tree is for, and the caller who
// holds none says so.
func HoldList(tree port.Tree, book model.Root) (List, error) {
	data, err := readList(tree, book)
	if err != nil {
		return List{}, err
	}
	list, err := ParseList(data)
	if err != nil {
		return List{}, err
	}
	if err := versions(list); err != nil {
		return List{}, err
	}
	if err := holds(tree, book, list); err != nil {
		return List{}, err
	}
	return list, nil
}
