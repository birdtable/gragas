package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldToLock is the check AtLock makes of the cached copy of the lock's
// release: the whole copy is held to its own digest list as a pinned copy is
// (release.HoldList: every listed file has its digest, a file the list does
// not name is refused), and the list must give BundlePath the lock's
// bundle_digest. A file edited, added or removed on the disk after the list
// was written, or a copy fetched again after the tag moved, is refused, and is
// never read as the release the lock names. The lock holds no digest of the
// list itself, so a list rewritten together with the files it names passes;
// this is a hold on a changed file, not on a rewritten list.
func heldToLock(tree port.Tree, lock *model.ProjectLock) func(model.Root) error {
	return func(book model.Root) error {
		if lock == nil {
			return nil
		}
		want := lock.BundleDigest
		list, err := release.HoldList(tree, book)
		if err != nil {
			return fmt.Errorf("hold the copy to its digest list: %w", err)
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
		return nil
	}
}
