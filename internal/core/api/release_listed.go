package coreapi

// The bytes of a file a release lists, held to the digest its list gives.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/port"
)

// listedBundle is the bytes of the release's bundle: those the release's
// check held to its walk, or else read again (listedFile).
func listedBundle(tree port.Tree, got release.Fetched) ([]byte, error) {
	if got.List.FormBytes != nil && release.Form(got.List) == BundlePath {
		return got.List.FormBytes, nil
	}
	return listedFile(tree, got, BundlePath, "none of its rules can be read")
}

// listedFile is the bytes of the file at in the release, read again as the
// release's own check reads each file, one plain file within MaxFile, once
// they have the digest its list gives: a release that does not list it is
// refused, saying what follows, and so is one whose file changed after the
// list was held to it, between the check and this read.
func listedFile(tree port.Tree, got release.Fetched, at, follows string) ([]byte, error) {
	want := listedDigest(got, at)
	if want == "" {
		return nil, &release.Refused{Cause: release.FileMissing, Msg: "the release lists no " + at + ", so " + follows}
	}
	data, err := tree.ReadWithin(got.Root, at, release.MaxFile, port.AnyName)
	if err != nil {
		return nil, fmt.Errorf("read %s of the release: %w", at, err)
	}
	if digest.Hex(data) != want {
		return nil, &release.Refused{Cause: release.FileChanged, Msg: at + " changed after the release was held to its fingerprint, and it is not read"}
	}
	return data, nil
}

// listedDigest is the digest the release's list gives the file at, "" when it
// does not list it.
func listedDigest(got release.Fetched, at string) string {
	for _, e := range got.List.Files {
		if e.Path == at {
			return e.Digest
		}
	}
	return ""
}
