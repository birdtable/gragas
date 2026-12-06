package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldToLock is the check AtLock makes of the cached copy of the lock's
// release: the copy's digest list must give BundlePath the lock's
// bundle_digest, and the bundle on the disk must still match the list. A copy
// edited on the disk, or fetched again after the tag moved, is refused naming
// both digests, and is never read as the release the lock names.
func heldToLock(tree port.Tree, lock *model.ProjectLock) func(model.Root) error {
	return func(book model.Root) error {
		if lock == nil {
			return nil
		}
		want := lock.BundleDigest
		data, err := tree.ReadSoleWithin(book, release.ListPath, release.MaxList)
		if err != nil {
			return fmt.Errorf("read %s, so the copy cannot be held to the lock's bundle_digest: %w", release.ListPath, err)
		}
		list, err := release.ParseList(data)
		if err != nil {
			return fmt.Errorf("read %s, so the copy cannot be held to the lock's bundle_digest: %w", release.ListPath, err)
		}
		listed := ""
		for _, e := range list.Files {
			if e.Path == BundlePath {
				listed = digest.Prefix + e.Digest
			}
		}
		if listed != want {
			return fmt.Errorf("its list gives %s the digest %q, and the lock's bundle_digest is %s: the copy changed after it was fetched, or the lock names another release", BundlePath, listed, want)
		}
		bundle, err := tree.ReadSoleWithin(book, BundlePath, release.MaxFile)
		if err != nil {
			return fmt.Errorf("read %s: %w", BundlePath, err)
		}
		if got := digest.Prefixed(bundle); got != want {
			return fmt.Errorf("%s has the digest %s, and the lock's bundle_digest is %s: the copy changed after it was fetched", BundlePath, got, want)
		}
		return nil
	}
}
