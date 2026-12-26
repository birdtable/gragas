package release

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ConfirmTag asks the source of want whether it has the release that want's
// content hash names, by the one tag of its version (AskTag), and answers what
// the tag says only where it states that hash. It is what lets a copy filled
// from an installed package be taken where nothing else vouches for its hash.
// A tag that states another is refused as HashMismatch. One that states none is
// not ready and no yes, and so is a versions folder, which has no tag: only the
// release's own files, fetched, show what such a source has. A source that is
// not reached, and one with no such tag, is the error of the ask. want needs a
// content hash. Nothing is written that says the release was confirmed, so the
// next run asks again.
func ConfirmTag(ctx context.Context, medium port.Medium, want Want) (model.TagInfo, error) {
	want.NeedHash = true
	info, stated, err := AskTag(ctx, medium, want)
	if err != nil {
		return model.TagInfo{}, err
	}
	switch stated {
	case want.ContentHash:
		return info, nil
	case "":
		return model.TagInfo{}, &NotReady{What: "fingerprint", Msg: "the source states no fingerprint for release " + want.Version + " of " + want.cutSaid(want.Source) + ", so it did not confirm the installed package"}
	}
	return model.TagInfo{}, refuse(HashMismatch, "the tag's message gives %s for release %s of %s, and the project's files hold it at %s: it is not the release that was meant, and it is not used", stated, want.Version, cut(want.Source), want.ContentHash)
}
