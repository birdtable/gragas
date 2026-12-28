package release

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// AskTag asks the source of want what the tag of its version says, for a
// release whose files came from an installed package, and answers it with the
// fingerprint the tag states. The commit and the message are of one tag, read
// by one call, and TagStates reads the message: a tag of another rulebook or
// another version is refused, and stated is "" for one that states no
// fingerprint. A caller that gets an error has no commit to write. Each ask is a
// call to the source, so two functions alone use it: ConfirmTag, which holds a
// release to a hash the caller has, that of a lock or one a person gave, and
// VouchTag, which says what a release no lock holds yet is to be held to.
func AskTag(ctx context.Context, medium port.Medium, want Want) (info model.TagInfo, stated string, err error) {
	if err := WantForm(want); err != nil {
		return model.TagInfo{}, "", err
	}
	if want.Name == "" {
		return model.TagInfo{}, "", errors.New("a tag is asked for by its rulebook's name, and none was given")
	}
	info, err = medium.Tag(ctx, want.Source, want.Version)
	if err != nil {
		return model.TagInfo{}, "", unready(err, want)
	}
	stated, err = TagStates(info, want.Name, want.Version)
	if err != nil {
		return model.TagInfo{}, "", err
	}
	return info, stated, nil
}
