package release

import (
	"context"
	"errors"
	"github.com/birdtable/gragas/internal/tally"

	"github.com/birdtable/gragas/internal/port"
)

// Held is the release want names as the releases cache already holds it,
// held to every check Fetch makes, for a run that fetches nothing: a check,
// or a plan without --apply. A release the cache does not hold is
// port.ErrNotFetched, whatever the fingerprint wanted, since there is no
// copy to hold to it; a run with no git is *NotReady. A copy the cache
// holds is held to the fingerprint wanted, an empty or malformed one
// refused, and a copy that fails a check is refused as Fetch refuses it,
// and left in the cache, since a run that fetches nothing removes nothing:
// the next Fetch removes it and fetches it again.
func Held(ctx context.Context, medium port.Medium, remote port.Remote, tree port.Tree, cache string, want Want) (Fetched, error) {
	defer tally.Start("release", "read the held copy")()
	if want.Source == "" || !semverRE.MatchString(want.Version) {
		return Fetched{}, WantForm(want)
	}
	held, err := medium.Held(ctx, want.Source, want.Version)
	if errors.Is(err, port.ErrNotFetched) {
		return Fetched{}, err
	}
	if err != nil {
		return Fetched{}, unready(err, want)
	}
	if err := WantForm(want); err != nil {
		return Fetched{}, err
	}
	return verify(ctx, remote, tree, cache, held, want)
}
