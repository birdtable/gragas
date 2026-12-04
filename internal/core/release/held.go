package release

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/port"
)

// Held is the release want names as the releases cache already holds it,
// held to every check Fetch makes, for a run that fetches nothing: a check,
// or a plan without --apply. A release the cache does not hold is
// port.ErrNotFetched; a run with no git is *NotReady. A copy that fails a
// check is refused as Fetch refuses it, and left in the cache, since a run
// that fetches nothing removes nothing: the next Fetch removes it and
// fetches it again.
func Held(ctx context.Context, remote port.Remote, tree port.Tree, cache string, want Want) (Fetched, error) {
	if err := wantForm(want); err != nil {
		return Fetched{}, err
	}
	root, err := remote.Fetched(ctx, want.Source, "v"+want.Version)
	if errors.Is(err, port.ErrNotFetched) {
		return Fetched{}, err
	}
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	return verify(ctx, remote, tree, cache, root, want)
}
