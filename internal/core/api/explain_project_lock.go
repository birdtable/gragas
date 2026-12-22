package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldToLock is the check AtLock makes of the cached copy of the lock's
// release: each file the lock holds a digest for is read from the copy and
// held to it. A file edited, removed or replaced on the disk after the release
// was fetched, or a copy fetched again after the tag moved, is refused, and is
// never read as the release the lock names. A file the lock does not name is
// not looked for: the lock holds the release's files, one digest each. A file
// with a second name, by a hard link, is read as any other: its bytes are held
// to the digest at this read, whichever name they were written through.
func heldToLock(tree port.Tree, lock *model.LockRecord) func(model.Root) error {
	return func(book model.Root) error {
		if lock == nil {
			return nil
		}
		for _, f := range lock.Files {
			data, err := tree.ReadWithin(book, f.Path, release.MaxFile, port.AnyName)
			if err != nil {
				return fmt.Errorf("read the copy's %s: %w", f.Path, err)
			}
			if got := digest.Prefixed(data); got != f.Digest {
				return fmt.Errorf("the copy's %s has the digest %s, and the lock holds %s: the copy changed after it was fetched, or the lock names another release", f.Path, got, f.Digest)
			}
		}
		return nil
	}
}
