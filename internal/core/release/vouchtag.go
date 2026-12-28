package release

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Vouch is what the tag of a release answers for a project that may take the
// release from an installed package (VouchTag).
type Vouch struct {
	// Tag is what the source says of the release: its commit is the one a lock
	// is to hold.
	Tag model.TagInfo
	// Hash is the fingerprint the tag states, which the package is held to. It
	// is "" where the tag states none, or the source is a versions folder and
	// has no tag: nothing then vouches for a package, and none is taken.
	Hash string
}

// VouchTag asks the source of want, by the one tag of its version (AskTag),
// what an installed package is to be held to, for init and upgrade, which
// choose a release no lock of the project holds yet. want's content hash is
// the one a person gave, "" for none, and it never stands in for the tag's:
//
//   - a tag that states a fingerprint vouches for it, and one that states
//     another than the hash given is refused (HashMismatch, Given);
//   - a tag that states none vouches for nothing. With no hash given it is
//     refused in Fetch's words, as no release made with gragas release;
//   - a versions folder vouches for nothing.
//
// A tag of another rulebook or version is refused, and a source that is not
// reached, or has no such tag, is the error of the ask. ConfirmTag is stricter:
// it needs a hash to hold the tag to, a lock's or a person's, and takes no
// silence.
func VouchTag(ctx context.Context, medium port.Medium, want Want) (Vouch, error) {
	info, stated, err := AskTag(ctx, medium, want)
	switch {
	case err != nil:
		return Vouch{}, err
	case info.Folder || stated == "" && want.ContentHash != "":
		return Vouch{Tag: info}, nil
	case stated == "":
		_, err := statedBy(info, want)
		return Vouch{}, err
	case want.ContentHash != "" && want.ContentHash != stated:
		r := refuse(HashMismatch, "the tag's message gives %s for release %s of %s, and %s gives %s: it is not the release that was meant, and it is not used", stated, want.Version, cut(want.Source), fieldOf(want), want.ContentHash)
		r.Given = true
		return Vouch{}, r
	}
	return Vouch{Tag: info, Hash: stated}, nil
}
